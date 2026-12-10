# T4 round-8 review seeds

Independent of the earlier rounds. Sources are the input. Built jars
and class files stay out of git.

JDK 21: `export JAVA_HOME="$(/usr/libexec/java_home -v 21)"`.
Every Go command needs `GOWORK=off`.
Do not modify PetClinic. Extract its nested Spring jars into the
scratch directory, never into the PetClinic tree.

Scratch goes under `$(scratch-root)`, in a directory named
`jago-review-t4r8-*`. Remove that directory when the run is finished.

`Missing` calls three classes that are on the compile class path and
then absent from the jar. `com.sun.notarealpackage` and
`javax.xml.bind` match the prefix guess; `com.example.absent` matches
nothing. None of the three packages is in `packs/jdk-packages.txt`.
`Surface` is a set of direct JDK calls that choose an implementation
or that earlier rounds used as the boundary. `emit.go` writes
`rev.r8.Wide`: two `ldc2_w` dynamic constants (descriptor `J`) and one
`ldc_w` of the same bootstrap. `CallProbe` calls
`jdk.incubator.vector.JagoProbe`, a class in a package of a system
module the default boot layer does not resolve. That class is a
dependency jar, not part of `round8.jar`. `JagoProbe.main` is the JVM
load witness: it runs from the class path, and it does not run when
`--add-modules jdk.incubator.vector` is set.

Rounds 1 to 7 are rebuilt from their own READMEs, with the Spring
jars extracted into scratch.

## Package list

```bash
"$JAVA_HOME/bin/javac" --release 21 -d "$dest/tools" \
  docs/reviews/T4-round8/src/tools/Packages.java
"$JAVA_HOME/bin/java" -cp "$dest/tools" Packages boot >"$dest/boot.txt"
"$JAVA_HOME/bin/java" -cp "$dest/tools" Packages system >"$dest/system.txt"
"$JAVA_HOME/bin/java" -cp "$dest/tools" Packages jrt >"$dest/jrt.txt"
"$JAVA_HOME/bin/java" -cp "$dest/tools" Packages unresolved >"$dest/unresolved.txt"
```

Compare the names (the file's `#` lines dropped) with `packs/jdk-packages.txt`.

## Build

```bash
root="$(scratch-root)"
dest="$root/jago-review-t4r8-seeds"
repo=/Users/marcelo/work/github.com/marcelocantos/jago
rm -rf "$dest"
mkdir -p "$dest/stub-classes" "$dest/app-classes" "$dest/craft-classes"
"$JAVA_HOME/bin/javac" --release 21 -g -d "$dest/stub-classes" \
  $(find docs/reviews/T4-round8/src/stub -name '*.java')
"$JAVA_HOME/bin/javac" --release 21 -g \
  --add-modules jdk.httpserver,jdk.jfr \
  -cp "$dest/stub-classes" -d "$dest/app-classes" \
  $(find docs/reviews/T4-round8/src/app -name '*.java')
GOWORK=off go run -tags t4review ./docs/reviews/T4-round8/emit.go "$dest/craft-classes"
mkdir -p "$dest/boot/BOOT-INF/classes"
cp -R "$dest/app-classes/." "$dest/boot/BOOT-INF/classes/"
cp -R "$dest/craft-classes/rev" "$dest/boot/BOOT-INF/classes/"
jar cf "$dest/round8.jar" -C "$dest/boot" .
```

The stub classes are not in `round8.jar`.

## Sweep

```bash
cd "$repo"
GOWORK=off go build -o "$dest/jago" ./cmd/jago
"$dest/jago" sweep -o "$dest/round8.json" "$dest/round8.jar"
"$JAVA_HOME/bin/javap" -v -p -c "$dest/craft-classes/rev/r8/Wide.class"
```
