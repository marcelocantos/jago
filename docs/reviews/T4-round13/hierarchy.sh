#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$1 binary=$2
j="$(/usr/libexec/java_home -v 21)/bin"
cd "$work"
mkdir -p hierarchy/out
"$j/javac" -proc:none -g -sourcepath '' -d hierarchy/out -cp 'seed-libs/*' "$here/TypeHierarchy.java"
"$j/jar" cf hierarchy.jar -C hierarchy/out .
"$j/java" -cp 'hierarchy.jar:seed-libs/*' hierarchy.TypeHierarchy
"$binary" sweep -o hierarchy/report.json hierarchy.jar seed-libs/*.jar
