#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$1 binary=$2
j="$(/usr/libexec/java_home -v 21)/bin"
libs="$work/seed-libs"
jspec="$work/pet/BOOT-INF/lib/jspecify-1.0.1.jar"
cd "$work"
mkdir -p pos/out modular/out
# Keep module-info out of javac's implicit source search while compiling the unnamed module.
"$j/javac" -proc:none -g -sourcepath '' -d pos/out -cp "$libs/*:$jspec" "$here/Positions.java" "$here/package-info.java" "$here/Roles.java"
"$j/jar" cf pos.jar -C pos/out .
"$j/java" -cp "pos.jar:$libs/*:$jspec" positions.Positions
"$j/java" -cp "pos.jar:$libs/*:$jspec" role.Roles
"$binary" sweep -o pos/report.json pos.jar "$jspec" "$libs"/*.jar
"$j/javap" -v -p pos/out/positions/*.class > pos/javap.txt
"$j/javac" -proc:none -g --module-path "$jspec" -d modular/out "$here/module-info.java" "$here/ModuleWitness.java"
"$j/jar" cf modular.jar -C modular/out .
"$j/java" --module-path "modular.jar:$jspec" -m review.position/modular.ModuleWitness
"$binary" sweep -o modular/report.json modular.jar "$jspec"
