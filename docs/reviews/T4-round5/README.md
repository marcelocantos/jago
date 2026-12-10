# T4 round-5 review seeds

Independent of the earlier rounds. Sources are the input. Built jars
and class files stay out of git.

JDK 21: `export JAVA_HOME="$(/usr/libexec/java_home -v 21)"`.
Every Go command needs `GOWORK=off`.
Do not modify PetClinic.

Scratch goes under `$(scratch-root)`, in a directory named
`jago-review-t4r5-*`. Remove that directory when the run is finished.

`Inherit` is javac's owner for a call on a kept subtype.
`Refs` is method references, arrays, fields, and packages outside
`java.lang`. `emit.go` writes the class files javac will not: the
constant-pool owner is the kept subtype, an `ldc` of a method handle,
calls whose owner is an array type, and a `Charset` stub with the
JDK's name and an empty body.

## Build

```bash
root="$(scratch-root)"
dest="$root/jago-review-t4r5-seeds"
repo=/Users/marcelo/work/github.com/marcelocantos/jago
rm -rf "$dest"
mkdir -p "$dest/app-classes" "$dest/craft-classes" "$dest/stub-classes"
"$JAVA_HOME/bin/javac" --release 21 -g \
  --add-modules jdk.httpserver,jdk.jfr \
  -d "$dest/app-classes" \
  $(find docs/reviews/T4-round5/src -name '*.java')
GOWORK=off go run -tags t4review ./docs/reviews/T4-round5/emit.go "$dest/craft-classes"
mkdir -p "$dest/boot/BOOT-INF/classes"
cp -R "$dest/app-classes/." "$dest/boot/BOOT-INF/classes/"
cp -R "$dest/craft-classes/rev" "$dest/boot/BOOT-INF/classes/"
jar cf "$dest/round5.jar" -C "$dest/boot" .
```

The stub `java/nio/charset/Charset.class` is not part of `round5.jar`.
It is a dependency jar, swept beside the app:

```bash
mkdir -p "$dest/stub/java/nio/charset"
cp "$dest/craft-classes/java/nio/charset/Charset.class" "$dest/stub/java/nio/charset/"
jar cf "$dest/stub-charset.jar" -C "$dest/stub" .
```

## Sweep

```bash
cd "$repo"
GOWORK=off go build -o "$dest/jago" ./cmd/jago
"$dest/jago" sweep -o "$dest/round5.json" "$dest/round5.jar"
"$dest/jago" sweep -o "$dest/round5-stub.json" "$dest/round5.jar" "$dest/stub-charset.jar"
```
