# T4 round-6 review seeds

Independent of the earlier rounds. Sources are the input. Built jars
and class files stay out of git.

JDK 21: `export JAVA_HOME="$(/usr/libexec/java_home -v 21)"`.
`jdk.jfr` and `com.sun.net.httpserver` need `--add-modules`.
Every Go command needs `GOWORK=off`.
Do not modify PetClinic. Extract its nested Spring jars into the
scratch directory.

Scratch goes under `$(scratch-root)`, in a directory named
`jago-review-t4r6-*`. Remove that directory when the run is finished.

`Attrib` is javac's owner for an inherited member: fields, interface
defaults, a member declared on the kept type and on a supertype,
`super` calls, a kept-kept-framework-JDK chain, a kept library class
between the application and the JDK, an abstract redeclaration, and
static members. `Hide` is a call whose owner name is a JDK type, so a
dependency jar can ship a class of that name. `emit.go` writes the
class files javac will not: a static call and a field whose constant-pool
owner is the kept subtype, one `ldc` method handle of each reference
kind, a constant-dynamic whose argument is `Class.forName`, an
`invokedynamic` on a known bootstrap with that constant nested in its
argument, and the stub classes.

## Build

```bash
root="$(scratch-root)"
dest="$root/jago-review-t4r6-seeds"
repo=/Users/marcelo/work/github.com/marcelocantos/jago
petjar=/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar
rm -rf "$dest"
mkdir -p "$dest/lib" "$dest/extract" "$dest/app-classes" "$dest/lib-classes" "$dest/craft-classes"
(
  cd "$dest/extract"
  jar xf "$petjar" \
    BOOT-INF/lib/spring-context-7.1.0.jar \
    BOOT-INF/lib/spring-core-7.1.0.jar
)
cp "$dest/extract"/BOOT-INF/lib/*.jar "$dest/lib/"
cp="$dest/lib/spring-context-7.1.0.jar:$dest/lib/spring-core-7.1.0.jar"
"$JAVA_HOME/bin/javac" --release 21 -g -cp "$cp" -d "$dest/lib-classes" \
  $(find docs/reviews/T4-round6/src/lib -name '*.java')
"$JAVA_HOME/bin/javac" --release 21 --add-modules jdk.httpserver,jdk.jfr -g \
  -cp "$cp:$dest/lib-classes" -d "$dest/app-classes" \
  $(find docs/reviews/T4-round6/src/app -name '*.java')
GOWORK=off go run -tags t4review ./docs/reviews/T4-round6/emit.go "$dest/craft-classes"
jar cf "$dest/revlib.jar" -C "$dest/lib-classes" .
mkdir -p "$dest/boot/BOOT-INF/classes" "$dest/boot/BOOT-INF/lib"
cp -R "$dest/app-classes/." "$dest/boot/BOOT-INF/classes/"
cp -R "$dest/craft-classes/rev" "$dest/boot/BOOT-INF/classes/"
cp "$dest/revlib.jar" "$dest/lib/spring-context-7.1.0.jar" "$dest/lib/spring-core-7.1.0.jar" \
  "$dest/boot/BOOT-INF/lib/"
jar cf "$dest/round6.jar" -C "$dest/boot" .
jar cf "$dest/stubs.jar" \
  -C "$dest/craft-classes" java \
  -C "$dest/craft-classes" javax \
  -C "$dest/craft-classes" org \
  -C "$dest/craft-classes" jdk \
  -C "$dest/craft-classes" com
```

`stubs.jar` contains every stub, including `java/nio/charset/Charset`.
Sweep the application alone, then beside the stub jar:

```bash
cd "$repo"
GOWORK=off go build -o "$dest/jago" ./cmd/jago
"$dest/jago" sweep -o "$dest/round6.json" "$dest/round6.jar"
"$dest/jago" sweep -o "$dest/round6-stubs.json" "$dest/round6.jar" "$dest/stubs.jar"
```
