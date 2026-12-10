# T4 round-7 review seeds

Independent of the earlier rounds. Sources are the input. Built jars
and class files stay out of git.

JDK 21: `export JAVA_HOME="$(/usr/libexec/java_home -v 21)"`.
`JSObject` needs `--add-modules jdk.jsobject`. The concealed packages
need `--add-exports`. Every Go command needs `GOWORK=off`.
Do not modify PetClinic.

Scratch goes under `$(scratch-root)`, in a directory named
`jago-review-t4r7-*`. Remove that directory when the run is finished.

`Script` calls `netscape.javascript.JSObject`, an exported JDK type
whose package is not in `jdkPackage`. `Sound` calls
`JARSoundbankReader.getSoundbank(URL)`, which `Class.forName`s service
names. `Img` calls `I18NImpl.getString`, which `Class.forName`s its
first argument. `Apple` calls `Application.getApplication`. `Both`
extends `Thread` and implements a framework interface that declares
`getContextClassLoader`. `OnlyFw` inherits that method from a framework
class that declares it. `UseHelper` calls `com.sun.org.apache.jago.Helper`,
a package the prefix claims and the JDK does not own; `Helper.main` is
the JVM load witness. `emit.go` writes the nested dynamics, the JAXB
call, and the stubs.

## Build

```bash
root="$(scratch-root)"
dest="$root/jago-review-t4r7-seeds"
repo=/Users/marcelo/work/github.com/marcelocantos/jago
rm -rf "$dest"
mkdir -p "$dest/app-classes" "$dest/lib-classes" "$dest/craft-classes"
"$JAVA_HOME/bin/javac" --release 21 -g -d "$dest/lib-classes" \
  $(find docs/reviews/T4-round7/src/lib -name '*.java')
# `--release` refuses `--add-exports` of a system module, so this
# compile uses the JDK 21 javac without `--release`.
"$JAVA_HOME/bin/javac" -g \
  --add-modules jdk.jsobject \
  --add-exports java.desktop/com.sun.media.sound=ALL-UNNAMED \
  --add-exports java.desktop/com.sun.imageio.plugins.common=ALL-UNNAMED \
  --add-exports java.desktop/com.apple.eawt=ALL-UNNAMED \
  -cp "$dest/lib-classes" -d "$dest/app-classes" \
  $(find docs/reviews/T4-round7/src/app -name '*.java')
GOWORK=off go run -tags t4review ./docs/reviews/T4-round7/emit.go "$dest/craft-classes"
jar cf "$dest/revlib.jar" -C "$dest/lib-classes" .
mkdir -p "$dest/boot/BOOT-INF/classes" "$dest/boot/BOOT-INF/lib"
cp -R "$dest/app-classes/." "$dest/boot/BOOT-INF/classes/"
cp -R "$dest/craft-classes/rev" "$dest/boot/BOOT-INF/classes/"
cp "$dest/revlib.jar" "$dest/boot/BOOT-INF/lib/"
jar cf "$dest/round7.jar" -C "$dest/boot" .
jar cf "$dest/stubs.jar" \
  -C "$dest/craft-classes" com \
  -C "$dest/craft-classes" netscape \
  -C "$dest/craft-classes" javax
```

## Sweep

```bash
cd "$repo"
GOWORK=off go build -o "$dest/jago" ./cmd/jago
"$dest/jago" sweep -o "$dest/round7.json" "$dest/round7.jar"
"$dest/jago" sweep -o "$dest/round7-stubs.json" "$dest/round7.jar" "$dest/stubs.jar"
"$JAVA_HOME/bin/java" -cp "$dest/lib-classes" com.sun.org.apache.jago.Helper
```
