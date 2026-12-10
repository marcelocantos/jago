# T4 round-4 review seeds

Independent of the earlier rounds. Sources are the input. Built jars
and class files stay out of git.

JDK 21: `export JAVA_HOME="$(/usr/libexec/java_home -v 21)"`.
`java.lang.foreign` is preview on this JDK, so the compile uses
`--enable-preview --release 21`.
Every Go command needs `GOWORK=off`.
Do not modify PetClinic.

Scratch goes under `$(scratch-root)`, in a directory named
`jago-review-t4r4-*`. Remove that directory when the run is finished.

`Factories` is the `when:` overload check and the factory methods that
take an implementation class name. `Loaders` is the JDK loader alias.
`Names` is class loading by a caller-supplied name outside the catalog.
`Serial` is deserialisation other than `ObjectInputStream`.
`Surface` is the denied packages (`javax.management`, `java.lang.foreign`)
next to `java.lang.management` MXBean reads.

## Build

```bash
root="$(scratch-root)"
dest="$root/jago-review-t4r4-seeds"
repo=/Users/marcelo/work/github.com/marcelocantos/jago
rm -rf "$dest"
mkdir -p "$dest/app-classes"
"$JAVA_HOME/bin/javac" --release 21 --enable-preview -g -d "$dest/app-classes" \
  $(find docs/reviews/T4-round4/src -name '*.java')
mkdir -p "$dest/boot/BOOT-INF/classes"
cp -R "$dest/app-classes/." "$dest/boot/BOOT-INF/classes/"
jar cf "$dest/round4.jar" -C "$dest/boot" .
```

## Sweep

```bash
cd "$repo"
GOWORK=off go build -o bin/jago ./cmd/jago
bin/jago sweep -o "$dest/round4.json" "$dest/round4.jar"
```
