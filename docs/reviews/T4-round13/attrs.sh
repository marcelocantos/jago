#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$1 census=$2
j="$(/usr/libexec/java_home -v 21)/bin"
asm="$census/reitti/cache/m2/org/ow2/asm"
cp="$asm/asm/9.9/asm-9.9.jar:$asm/asm-commons/9.9/asm-commons-9.9.jar:$asm/asm-tree/9.9/asm-tree-9.9.jar"
mkdir -p "$work/visitor"
"$j/javac" -proc:none -d "$work/visitor" -cp "$cp" "$here/Attributes.java"
for n in mall lite; do
  "$j/java" -cp "$work/visitor:$cp:$work/$n/BOOT-INF/classes:$work/$n/BOOT-INF/lib/*" review.Attributes "$work/$n/BOOT-INF/classes" > "$work/$n/attrs.tsv"
done
