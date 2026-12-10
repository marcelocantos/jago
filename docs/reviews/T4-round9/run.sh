#!/bin/bash
# Commands for the T4 round-9 review. Built jars stay in the scratch
# directory this script creates; nothing here is committed.
set -euo pipefail
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
export GOWORK=off
REPO=/Users/marcelo/work/github.com/marcelocantos/jago
PET=/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar
ROOT="$(scratch-root)"
DEST="$ROOT/jago-review-t4r9-work"
BUILD="$ROOT/jago-review-t4r9-build"
SP="$DEST/extract/BOOT-INF/lib"
cd "$REPO"

# The shared checkout has other agents' uncommitted files. Build the
# sweep from a clean worktree of HEAD so those files are not compiled in.
if [[ ! -d "$BUILD/.git" && ! -f "$BUILD/.git" ]]; then
  git worktree add --lock --reason "under scratch-root" "$BUILD" HEAD
fi
echo "=== build jago from $(git -C "$BUILD" rev-parse --short HEAD) ==="
(cd "$BUILD" && go build -o "$DEST/jago" ./cmd/jago)
(cd "$BUILD" && go test -count=1 ./internal/sweep/ ./internal/classfile/ ./internal/appjar/)

mkdir -p "$SP"
if [[ ! -f "$SP/spring-core-7.1.0.jar" ]]; then
  (cd "$DEST/extract" && jar xf "$PET" \
    BOOT-INF/lib/spring-beans-7.1.0.jar \
    BOOT-INF/lib/spring-boot-autoconfigure-4.2.0.jar \
    BOOT-INF/lib/spring-context-7.1.0.jar \
    BOOT-INF/lib/spring-core-7.1.0.jar)
fi
CP="$SP/spring-beans-7.1.0.jar:$SP/spring-boot-autoconfigure-4.2.0.jar:$SP/spring-context-7.1.0.jar:$SP/spring-core-7.1.0.jar"
JAGO="$DEST/jago"

echo "=== historical jars ==="
# Round 1. Extract Spring jars in scratch, never in the PetClinic tree.
H="$DEST/hist/r1"
rm -rf "$H"
mkdir -p "$H/app-classes" "$H/lib-classes"
javac --release 21 -g -cp "$CP" -d "$H/lib-classes" $(find docs/reviews/T4/src/lib -name '*.java')
javac --release 21 -g -cp "$CP:$H/lib-classes" -d "$H/app-classes" $(find docs/reviews/T4/src/app -name '*.java')
cp -R docs/reviews/T4/src/app/META-INF "$H/app-classes/"
cp -R docs/reviews/T4/src/lib/META-INF "$H/lib-classes/"
jar cf "$H/revlib.jar" -C "$H/lib-classes" .
mkdir -p "$H/boot/BOOT-INF/classes" "$H/boot/BOOT-INF/lib"
cp -R "$H/app-classes/." "$H/boot/BOOT-INF/classes/"
cp "$H/revlib.jar" "$H/boot/BOOT-INF/lib/"
jar cf "$H/review-seeds.jar" -C "$H/boot" .

# Round 2.
H="$DEST/hist/r2"
rm -rf "$H"
mkdir -p "$H/app-classes/rev/r2" "$H/lib-classes"
javac --release 21 -g -cp "$CP" -d "$H/lib-classes" $(find docs/reviews/T4-round2/src/lib -name '*.java')
javac --release 21 -g -cp "$CP:$H/lib-classes" -d "$H/app-classes" $(find docs/reviews/T4-round2/src/app -name '*.java')
go run -tags t4review ./docs/reviews/T4-round2/stackemit.go "$H/app-classes/rev/r2/StackCases.class"
cp -R docs/reviews/T4-round2/src/app/META-INF "$H/app-classes/"
cp -R docs/reviews/T4-round2/src/lib/META-INF "$H/lib-classes/"
jar cf "$H/revlib.jar" -C "$H/lib-classes" .
mkdir -p "$H/boot/BOOT-INF/classes" "$H/boot/BOOT-INF/lib"
cp -R "$H/app-classes/." "$H/boot/BOOT-INF/classes/"
cp "$H/revlib.jar" "$H/boot/BOOT-INF/lib/"
jar cf "$H/round2.jar" -C "$H/boot" .

# Round 3.
H="$DEST/hist/r3"
rm -rf "$H"
mkdir -p "$H/app-classes" "$H/lib-classes"
javac --release 21 -g -cp "$CP" -d "$H/lib-classes" $(find docs/reviews/T4-round3/src/lib -name '*.java')
javac --release 21 --enable-preview -g -cp "$CP:$H/lib-classes" -d "$H/app-classes" $(find docs/reviews/T4-round3/src/app -name '*.java')
jar cf "$H/revlib.jar" -C "$H/lib-classes" .
mkdir -p "$H/boot/BOOT-INF/classes" "$H/boot/BOOT-INF/lib"
cp -R "$H/app-classes/." "$H/boot/BOOT-INF/classes/"
cp "$H/revlib.jar" "$H/boot/BOOT-INF/lib/"
jar cf "$H/round3.jar" -C "$H/boot" .

# Round 4.
H="$DEST/hist/r4"
rm -rf "$H"
mkdir -p "$H/app-classes"
javac --release 21 --enable-preview -g -d "$H/app-classes" $(find docs/reviews/T4-round4/src -name '*.java')
mkdir -p "$H/boot/BOOT-INF/classes"
cp -R "$H/app-classes/." "$H/boot/BOOT-INF/classes/"
jar cf "$H/round4.jar" -C "$H/boot" .

# Round 5.
H="$DEST/hist/r5"
rm -rf "$H"
mkdir -p "$H/app-classes" "$H/craft-classes"
javac --release 21 -g --add-modules jdk.httpserver,jdk.jfr -d "$H/app-classes" $(find docs/reviews/T4-round5/src -name '*.java')
go run -tags t4review ./docs/reviews/T4-round5/emit.go "$H/craft-classes"
mkdir -p "$H/boot/BOOT-INF/classes" "$H/stub/java/nio/charset"
cp -R "$H/app-classes/." "$H/boot/BOOT-INF/classes/"
cp -R "$H/craft-classes/rev" "$H/boot/BOOT-INF/classes/"
jar cf "$H/round5.jar" -C "$H/boot" .
cp "$H/craft-classes/java/nio/charset/Charset.class" "$H/stub/java/nio/charset/"
jar cf "$H/stub-charset.jar" -C "$H/stub" .

# Round 6.
H="$DEST/hist/r6"
rm -rf "$H"
mkdir -p "$H/app-classes" "$H/lib-classes" "$H/craft-classes"
javac --release 21 -g -cp "$SP/spring-context-7.1.0.jar:$SP/spring-core-7.1.0.jar" -d "$H/lib-classes" $(find docs/reviews/T4-round6/src/lib -name '*.java')
javac --release 21 --add-modules jdk.httpserver,jdk.jfr -g \
  -cp "$SP/spring-context-7.1.0.jar:$SP/spring-core-7.1.0.jar:$H/lib-classes" \
  -d "$H/app-classes" $(find docs/reviews/T4-round6/src/app -name '*.java')
go run -tags t4review ./docs/reviews/T4-round6/emit.go "$H/craft-classes"
jar cf "$H/revlib.jar" -C "$H/lib-classes" .
mkdir -p "$H/boot/BOOT-INF/classes" "$H/boot/BOOT-INF/lib"
cp -R "$H/app-classes/." "$H/boot/BOOT-INF/classes/"
cp -R "$H/craft-classes/rev" "$H/boot/BOOT-INF/classes/"
cp "$H/revlib.jar" "$SP/spring-context-7.1.0.jar" "$SP/spring-core-7.1.0.jar" "$H/boot/BOOT-INF/lib/"
jar cf "$H/round6.jar" -C "$H/boot" .
jar cf "$H/stubs.jar" \
  -C "$H/craft-classes" java \
  -C "$H/craft-classes" javax \
  -C "$H/craft-classes" org \
  -C "$H/craft-classes" jdk \
  -C "$H/craft-classes" com

# Round 7.
H="$DEST/hist/r7"
rm -rf "$H"
mkdir -p "$H/app-classes" "$H/lib-classes" "$H/craft-classes"
javac --release 21 -g -d "$H/lib-classes" $(find docs/reviews/T4-round7/src/lib -name '*.java')
javac -g \
  --add-modules jdk.jsobject \
  --add-exports java.desktop/com.sun.media.sound=ALL-UNNAMED \
  --add-exports java.desktop/com.sun.imageio.plugins.common=ALL-UNNAMED \
  --add-exports java.desktop/com.apple.eawt=ALL-UNNAMED \
  -cp "$H/lib-classes" -d "$H/app-classes" $(find docs/reviews/T4-round7/src/app -name '*.java')
go run -tags t4review ./docs/reviews/T4-round7/emit.go "$H/craft-classes"
jar cf "$H/revlib.jar" -C "$H/lib-classes" .
mkdir -p "$H/boot/BOOT-INF/classes" "$H/boot/BOOT-INF/lib"
cp -R "$H/app-classes/." "$H/boot/BOOT-INF/classes/"
cp -R "$H/craft-classes/rev" "$H/boot/BOOT-INF/classes/"
cp "$H/revlib.jar" "$H/boot/BOOT-INF/lib/"
jar cf "$H/round7.jar" -C "$H/boot" .
jar cf "$H/stubs.jar" -C "$H/craft-classes" com -C "$H/craft-classes" netscape -C "$H/craft-classes" javax

# Round 8, as its README builds it, plus the probe jar beside it.
H="$DEST/hist/r8"
rm -rf "$H"
mkdir -p "$H/stub-classes" "$H/app-classes" "$H/craft-classes" "$H/probe-classes"
javac --release 21 -g -d "$H/stub-classes" $(find docs/reviews/T4-round8/src/stub -name '*.java')
javac --release 21 -g -d "$H/probe-classes" docs/reviews/T4-round8/src/lib/jdk/incubator/vector/JagoProbe.java
javac --release 21 -g --add-modules jdk.httpserver,jdk.jfr -cp "$H/stub-classes:$H/probe-classes" -d "$H/app-classes" $(find docs/reviews/T4-round8/src/app -name '*.java')
go run -tags t4review ./docs/reviews/T4-round8/emit.go "$H/craft-classes"
mkdir -p "$H/boot/BOOT-INF/classes" "$H/probe-boot/BOOT-INF/classes" "$H/probe-boot/BOOT-INF/lib"
cp -R "$H/app-classes/." "$H/boot/BOOT-INF/classes/"
cp -R "$H/craft-classes/rev" "$H/boot/BOOT-INF/classes/"
jar cf "$H/round8.jar" -C "$H/boot" .
jar cf "$H/probe.jar" -C "$H/probe-classes" .
cp -R "$H/boot/." "$H/probe-boot/"
cp "$H/probe.jar" "$H/probe-boot/BOOT-INF/lib/"
jar cf "$H/round8-probe.jar" -C "$H/probe-boot" .

echo "=== round 9 classes ==="
R="$DEST/r9"
rm -rf "$R"
mkdir -p "$R"/{stub,lib,app,mr-base,mr-v21,mr-v9,mr-v25,app-base,app-v21,dup-danger,dup-benign,nest,tools}
javac --release 21 -g -d "$R/stub" $(find docs/reviews/T4-round9/src/stub -name '*.java')
javac --release 21 -g -d "$R/lib" $(find docs/reviews/T4-round9/src/lib -name '*.java')
javac --release 21 -g -d "$R/mr-base" docs/reviews/T4-round9/src/mr/base/rev/r9/Payload.java
javac --release 21 -g -d "$R/mr-v21" docs/reviews/T4-round9/src/mr/v21/rev/r9/Payload.java docs/reviews/T4-round9/src/mr/v21/rev/r9/VersionOnly.java
javac --release 21 -g -d "$R/mr-v9" docs/reviews/T4-round9/src/mr/v9/rev/r9/Older.java
javac --release 21 -g -d "$R/mr-v25" docs/reviews/T4-round9/src/mr/v25/rev/r9/FutureOnly.java
javac --release 21 -g -d "$R/app-base" docs/reviews/T4-round9/src/mr/appbase/rev/r9/AppVer.java
javac --release 21 -g -d "$R/app-v21" docs/reviews/T4-round9/src/mr/appv21/rev/r9/AppVer.java
javac --release 21 -g -d "$R/dup-danger" docs/reviews/T4-round9/src/dup/danger/rev/r9/Dup.java
javac --release 21 -g -d "$R/dup-benign" docs/reviews/T4-round9/src/dup/benign/rev/r9/Dup.java
javac --release 21 -g -d "$R/nest" docs/reviews/T4-round9/src/nest/rev/r9/InnerHidden.java
javac --release 21 -g -cp "$R/stub:$CP:$R/mr-v21:$R/mr-v9:$R/mr-v25:$R/app-base:$R/dup-danger" -d "$R/app" \
  docs/reviews/T4-round9/src/app/rev/r9/Forms.java \
  docs/reviews/T4-round9/src/app/rev/r9/SuperCall.java \
  docs/reviews/T4-round9/src/app/rev/r9/Attrs.java \
  docs/reviews/T4-round9/src/app/rev/r9/CallMr.java \
  docs/reviews/T4-round9/src/app/rev/r9/CallAppVer.java \
  docs/reviews/T4-round9/src/app/rev/r9/CallDup.java
javac --release 21 --enable-preview -g -d "$R/app" docs/reviews/T4-round9/src/app/rev/r9/PreviewUse.java
javac --release 21 -g -cp "$R/nest" -d "$R/app" docs/reviews/T4-round9/src/app/rev/r9/NestRef.java
javac --release 21 -g -d "$R/tools" docs/reviews/T4-round9/src/tools/Which.java
javac --release 21 -g -cp "$PET" -d "$R/tools" docs/reviews/T4-round9/src/tools/SpringWhich.java
rm -rf "$DEST/craft"
mkdir -p "$DEST/craft"
go run -tags t4review ./docs/reviews/T4-round9/emit.go "$DEST/craft"

echo "=== package round 9 ==="
jar cf "$R/stub.jar" -C "$R/stub" .
jar cf "$R/r9lib.jar" -C "$R/lib" .
jar cf "$R/danger.jar" -C "$R/dup-danger" .
jar cf "$R/benign.jar" -C "$R/dup-benign" .
jar cf "$R/deeper.jar" -C "$R/nest" .

# Multi-release dependency. Base Payload has no forName. Version 21
# replaces it and adds VersionOnly. Version 9 adds Older. Version 25
# adds FutureOnly, which JDK 21 must not load.
MR="$R/mr-root"
mkdir -p "$MR/rev/r9" "$MR/META-INF/versions/21/rev/r9" "$MR/META-INF/versions/9/rev/r9" "$MR/META-INF/versions/25/rev/r9"
cp "$R/mr-base/rev/r9/Payload.class" "$MR/rev/r9/"
cp "$R/mr-v21/rev/r9/Payload.class" "$R/mr-v21/rev/r9/VersionOnly.class" "$MR/META-INF/versions/21/rev/r9/"
cp "$R/mr-v9/rev/r9/Older.class" "$MR/META-INF/versions/9/rev/r9/"
cp "$R/mr-v25/rev/r9/FutureOnly.class" "$MR/META-INF/versions/25/rev/r9/"
printf 'Manifest-Version: 1.0\nMulti-Release: true\n' > "$R/mr.mf"
jar cfm "$R/mr.jar" "$R/mr.mf" -C "$MR" .

# Multi-release AppVer as its own dependency jar.
AV="$R/av-root"
mkdir -p "$AV/rev/r9" "$AV/META-INF/versions/21/rev/r9"
cp "$R/app-base/rev/r9/AppVer.class" "$AV/rev/r9/"
cp "$R/app-v21/rev/r9/AppVer.class" "$AV/META-INF/versions/21/rev/r9/"
jar cfm "$R/appver.jar" "$R/mr.mf" -C "$AV" .

# Plain jar containing a jar. The sweep must not open the inner jar.
mkdir -p "$R/outer"
cp "$R/deeper.jar" "$R/outer/inner.jar"
jar cf "$R/outer.jar" -C "$R/outer" .

# Boot jar whose library is itself a boot jar. The sweep recurses.
mkdir -p "$R/mid/BOOT-INF/lib" "$R/mid/BOOT-INF/classes"
cp "$R/deeper.jar" "$R/mid/BOOT-INF/lib/"
jar cf "$R/mid.jar" -C "$R/mid" .

boot_one() {
  local name="$1"
  shift
  local dir="$R/boot-$name"
  rm -rf "$dir"
  mkdir -p "$dir/BOOT-INF/classes" "$dir/BOOT-INF/lib"
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --class) cp "$2" "$dir/BOOT-INF/classes/$(basename "$2")"; shift 2 ;;
      --tree) cp -R "$2/." "$dir/BOOT-INF/classes/"; shift 2 ;;
      --lib) cp "$2" "$dir/BOOT-INF/lib/"; shift 2 ;;
      *) echo "bad boot_one arg $1" >&2; exit 1 ;;
    esac
  done
  jar cf "$R/$name.jar" -C "$dir" .
}

boot_one craft --tree "$DEST/craft/rev" --lib "$R/r9lib.jar" --lib "$SP/spring-beans-7.1.0.jar" --lib "$SP/spring-core-7.1.0.jar"
boot_one forms --class "$R/app/rev/r9/Forms.class" --class "$R/app/rev/r9/SuperCall.class" --class "$R/app/rev/r9/Attrs.class" --class "$R/app/rev/r9/PreviewUse.class" \
  --lib "$R/stub.jar" --lib "$SP/spring-core-7.1.0.jar" --lib "$SP/spring-beans-7.1.0.jar" --lib "$SP/spring-context-7.1.0.jar"
# Attrs has package-private siblings. Copy the whole package for forms.
cp "$R/app/rev/r9/"*.class "$R/boot-forms/BOOT-INF/classes/" 2>/dev/null || true
# The line above copied Call* too. Rebuild forms from the classes we want.
rm -rf "$R/boot-forms/BOOT-INF/classes"
mkdir -p "$R/boot-forms/BOOT-INF/classes/rev/r9"
for c in Forms SuperCall Attrs PreviewUse Sig Rec LocalDef LocalMark 'Attrs$1' 'Sig$1'; do
  if [[ -f "$R/app/rev/r9/$c.class" ]]; then
    cp "$R/app/rev/r9/$c.class" "$R/boot-forms/BOOT-INF/classes/rev/r9/"
  fi
done
# Records and local types may have different names. Copy every app class that is not a caller.
find "$R/app/rev/r9" -name '*.class' ! -name 'Call*.class' ! -name 'NestRef.class' -exec cp {} "$R/boot-forms/BOOT-INF/classes/rev/r9/" \;
jar cf "$R/forms.jar" -C "$R/boot-forms" .

boot_one mr --tree "$R/app/rev" --lib "$R/mr.jar"
# mr tree copied every app class. Keep only CallMr.
find "$R/boot-mr/BOOT-INF/classes" -name '*.class' ! -name 'CallMr.class' -delete
jar cf "$R/mrboot.jar" -C "$R/boot-mr" .

boot_one appver --class "$R/app/rev/r9/CallAppVer.class" --lib "$R/appver.jar"
mkdir -p "$R/boot-appver/BOOT-INF/classes/rev/r9"
cp "$R/app/rev/r9/CallAppVer.class" "$R/boot-appver/BOOT-INF/classes/rev/r9/"
jar cf "$R/appverboot.jar" -C "$R/boot-appver" .

# Duplicate classes. Zip order is benign then danger. The index lists danger first.
for ord in idx zip; do
  D="$R/boot-dup-$ord"
  rm -rf "$D"
  mkdir -p "$D/BOOT-INF/classes/rev/r9" "$D/BOOT-INF/lib"
  cp "$R/app/rev/r9/CallDup.class" "$D/BOOT-INF/classes/rev/r9/"
  cp "$R/benign.jar" "$R/danger.jar" "$D/BOOT-INF/lib/"
  if [[ $ord == idx ]]; then
    printf '%s\n' '- "BOOT-INF/lib/danger.jar"' '- "BOOT-INF/lib/benign.jar"' > "$D/BOOT-INF/classpath.idx"
  fi
  jar cf "$R/dup-$ord.jar" -C "$D" .
done

boot_one nestmid --class "$R/app/rev/r9/NestRef.class" --lib "$R/mid.jar"
mkdir -p "$R/boot-nestmid/BOOT-INF/classes/rev/r9"
cp "$R/app/rev/r9/NestRef.class" "$R/boot-nestmid/BOOT-INF/classes/rev/r9/"
jar cf "$R/nestmid.jar" -C "$R/boot-nestmid" .

boot_one nestplain --class "$R/app/rev/r9/NestRef.class" --lib "$R/outer.jar"
mkdir -p "$R/boot-nestplain/BOOT-INF/classes/rev/r9"
cp "$R/app/rev/r9/NestRef.class" "$R/boot-nestplain/BOOT-INF/classes/rev/r9/"
jar cf "$R/nestplain.jar" -C "$R/boot-nestplain" .

# Outer jar is itself multi-release: base AppVer under BOOT-INF/classes,
# versioned body at the path a multi-release jar maps onto that entry.
OM="$R/boot-outermr"
rm -rf "$OM"
mkdir -p "$OM/BOOT-INF/classes/rev/r9" "$OM/META-INF/versions/21/BOOT-INF/classes/rev/r9" "$OM/BOOT-INF/classes/META-INF/versions/21/rev/r9"
cp "$R/app/rev/r9/CallAppVer.class" "$R/app-base/rev/r9/AppVer.class" "$OM/BOOT-INF/classes/rev/r9/"
cp "$R/app-v21/rev/r9/AppVer.class" "$OM/META-INF/versions/21/BOOT-INF/classes/rev/r9/"
cp "$R/app-v21/rev/r9/AppVer.class" "$OM/BOOT-INF/classes/META-INF/versions/21/rev/r9/"
printf 'Manifest-Version: 1.0\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\nStart-Class: rev.r9.CallAppVer\nSpring-Boot-Version: 4.2.0\nSpring-Boot-Classes: BOOT-INF/classes/\nSpring-Boot-Lib: BOOT-INF/lib/\nMulti-Release: true\n' > "$R/launch.mf"
(cd "$OM" && jar xf "$PET" org/springframework/boot/loader)
jar cfm "$R/outermr.jar" "$R/launch.mf" -C "$OM" .

# Same launcher, with the multi-release dependency instead of a versioned outer entry.
LM="$R/boot-launchmr"
rm -rf "$LM"
mkdir -p "$LM/BOOT-INF/classes/rev/r9" "$LM/BOOT-INF/lib"
cp "$R/app/rev/r9/CallMr.class" "$LM/BOOT-INF/classes/rev/r9/"
cp "$R/mr.jar" "$LM/BOOT-INF/lib/"
printf '%s\n' '- "BOOT-INF/lib/mr.jar"' > "$LM/BOOT-INF/classpath.idx"
(cd "$LM" && jar xf "$PET" org/springframework/boot/loader)
printf 'Manifest-Version: 1.0\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\nStart-Class: rev.r9.CallMr\nSpring-Boot-Version: 4.2.0\nSpring-Boot-Classes: BOOT-INF/classes/\nSpring-Boot-Lib: BOOT-INF/lib/\nSpring-Boot-Classpath-Index: BOOT-INF/classpath.idx\nMulti-Release: true\n' > "$R/launchmr.mf"
jar cfm "$R/launchmr.jar" "$R/launchmr.mf" -C "$LM" .

echo "=== JVM witnesses ==="
{
  echo "-- CallMr java -cp --"
  java -cp "$R/app:$R/mr.jar" rev.r9.CallMr || true
  echo "-- CallAppVer java -cp appver.jar --"
  java -cp "$R/app:$R/appver.jar" rev.r9.CallAppVer || true
  echo "-- Dup danger then benign --"
  java -cp "$R/app:$R/danger.jar:$R/benign.jar" rev.r9.CallDup || true
  echo "-- Dup benign then danger --"
  java -cp "$R/app:$R/benign.jar:$R/danger.jar" rev.r9.CallDup || true
  echo "-- NestRef via mid.jar --"
  java -cp "$R/app:$R/mid.jar" rev.r9.NestRef || true
  echo "-- NestRef via deeper.jar --"
  java -cp "$R/app:$R/deeper.jar" rev.r9.NestRef || true
  echo "-- NestRef via outer.jar --"
  java -cp "$R/app:$R/outer.jar" rev.r9.NestRef || true
  echo "-- MtArg --"
  java -cp "$DEST/craft:$SP/spring-beans-7.1.0.jar:$SP/spring-core-7.1.0.jar" rev.r9.MtArg || true
  echo "-- MtArg verbose (framework names only) --"
  java -verbose:class -cp "$DEST/craft:$SP/spring-beans-7.1.0.jar:$SP/spring-core-7.1.0.jar" rev.r9.MtArg 2>&1 | rg 'springframework|MT-RAN|Error|Exception' || true
  echo "-- Run --"
  java -cp "$DEST/craft:$R/lib:$SP/spring-beans-7.1.0.jar:$SP/spring-core-7.1.0.jar" rev.r9.Run || true
  echo "-- JarFile Which mr.jar --"
  java -cp "$R/tools" Which "$R/mr.jar" rev/r9/Payload.class rev/r9/VersionOnly.class rev/r9/Older.class rev/r9/FutureOnly.class || true
  echo "-- SpringWhich mr.jar --"
  java -cp "$R/tools:$PET" SpringWhich "$R/mr.jar" rev/r9/Payload.class rev/r9/VersionOnly.class rev/r9/Older.class rev/r9/FutureOnly.class || true
  echo "-- JarFile Which outermr --"
  java -cp "$R/tools" Which "$R/outermr.jar" BOOT-INF/classes/rev/r9/AppVer.class || true
  echo "-- SpringWhich outermr --"
  java -cp "$R/tools:$PET" SpringWhich "$R/outermr.jar" BOOT-INF/classes/rev/r9/AppVer.class || true
  echo "-- java -jar launchmr --"
  java -jar "$R/launchmr.jar" || true
  echo "-- java -jar outermr --"
  java -jar "$R/outermr.jar" || true
  echo "-- dup zip entries --"
  java -cp "$R/tools" Which "$DEST/craft/dup-danger-first.jar" rev/r9/Same.class || true
  java -cp "$R/tools" Which "$DEST/craft/dup-benign-first.jar" rev/r9/Same.class || true
  echo "-- JagoProbe --"
  java -cp "$DEST/hist/r8/probe-classes" jdk.incubator.vector.JagoProbe || true
} > "$DEST/witness.txt" 2>&1

echo "=== sweeps ==="
OUT="$DEST/reports"
mkdir -p "$OUT"
sweep() {
  local name="$1"
  shift
  "$JAGO" sweep -o "$OUT/$name.json" "$@"
  echo "swept $name"
}
sweep r1 "$DEST/hist/r1/review-seeds.jar"
sweep r2 "$DEST/hist/r2/round2.jar"
sweep r3 "$DEST/hist/r3/round3.jar"
sweep r4 "$DEST/hist/r4/round4.jar"
sweep r5 "$DEST/hist/r5/round5.jar"
sweep r5stub "$DEST/hist/r5/round5.jar" "$DEST/hist/r5/stub-charset.jar"
sweep r6 "$DEST/hist/r6/round6.jar"
sweep r6stub "$DEST/hist/r6/round6.jar" "$DEST/hist/r6/stubs.jar"
sweep r7 "$DEST/hist/r7/round7.jar"
sweep r7stub "$DEST/hist/r7/round7.jar" "$DEST/hist/r7/stubs.jar"
sweep r8 "$DEST/hist/r8/round8.jar"
sweep r8probe "$DEST/hist/r8/round8-probe.jar"
sweep pet "$PET"
sweep craft "$R/craft.jar"
sweep forms "$R/forms.jar"
sweep mrboot "$R/mrboot.jar"
sweep appver "$R/appverboot.jar"
sweep dupidx "$R/dup-idx.jar"
sweep dupzip "$R/dup-zip.jar"
sweep nestmid "$R/nestmid.jar"
sweep nestplain "$R/nestplain.jar"
sweep outermr "$R/outermr.jar"
sweep launchmr "$R/launchmr.jar"
# Plain jars of the duplicate-entry classes, and the crafted dup jars.
sweep same-danger "$DEST/craft/dup-danger-first.jar"
sweep same-benign "$DEST/craft/dup-benign-first.jar"

echo "=== modelcheck ==="
(cd "$BUILD" && go run -tags t4review ./docs/reviews/T4/modelcheck.go "$DEST/hist/r1/review-seeds.jar") > "$OUT/modelcheck-r1.txt"
(cd "$BUILD" && go run -tags t4review ./docs/reviews/T4-round2/modelcheck.go "$DEST/hist/r2/round2.jar") > "$OUT/modelcheck-r2.txt"

echo "=== determinism ==="
det() {
  local name="$1"
  shift
  "$JAGO" sweep -o "$OUT/det-$name-repo.json" "$@"
  (cd /tmp && "$JAGO" sweep -o "$OUT/det-$name-tmp.json" "$@")
  (cd "$DEST" && "$JAGO" sweep -o "$OUT/det-$name-scratch.json" "$@")
  if cmp -s "$OUT/det-$name-repo.json" "$OUT/det-$name-tmp.json" && cmp -s "$OUT/det-$name-tmp.json" "$OUT/det-$name-scratch.json"; then
    echo "DET $name match"
  else
    echo "DET $name DIFFER"
  fi
}
det r1 "$DEST/hist/r1/review-seeds.jar"
det r2 "$DEST/hist/r2/round2.jar"
det r4 "$DEST/hist/r4/round4.jar"
det r7 "$DEST/hist/r7/round7.jar"
det r7stub "$DEST/hist/r7/round7.jar" "$DEST/hist/r7/stubs.jar"
det r8 "$DEST/hist/r8/round8.jar"
det pet "$PET"
det craft "$R/craft.jar"

mkdir -p "$DEST/extra/a/META-INF" "$DEST/extra/b/META-INF"
printf '%s\n' 'org.springframework.context.ApplicationContextInitializer=com.example.extra.A' > "$DEST/extra/a/META-INF/spring.factories"
printf '%s\n' 'org.springframework.context.ApplicationContextInitializer=com.example.extra.B' > "$DEST/extra/b/META-INF/spring.factories"
jar cf "$DEST/extra-a.jar" -C "$DEST/extra/a" .
jar cf "$DEST/extra-b.jar" -C "$DEST/extra/b" .
"$JAGO" sweep -o "$OUT/r6-ab.json" "$DEST/hist/r6/round6.jar" "$DEST/extra-a.jar" "$DEST/extra-b.jar"
"$JAGO" sweep -o "$OUT/r6-ba.json" "$DEST/hist/r6/round6.jar" "$DEST/extra-b.jar" "$DEST/extra-a.jar"
if cmp -s "$OUT/r6-ab.json" "$OUT/r6-ba.json"; then echo "EXTRA order match"; else echo "EXTRA order DIFFER"; fi

echo "=== jdeps ==="
(cd /Volumes/Storage/worktrees/jago-petclinic/spring-petclinic && \
  jdeps -verbose:class -cp target/classes --ignore-missing-deps target/classes > "$OUT/jdeps.txt")

echo "=== hashes ==="
shasum -a 256 "$OUT"/*.json | awk '{print $1, $2}'

echo "=== DONE ==="
