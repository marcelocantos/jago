#!/usr/bin/env bash
set -euo pipefail
d=$(cd "$(dirname "$0")" && pwd)
root=$(scratch-root)
s="$root/jago-review-t4r15-data" c="$root/jago-census"
j="$(/usr/libexec/java_home -v 21)/bin"
a="$c/reitti/cache/m2/org/ow2/asm"
cp="$a/asm/9.9/asm-9.9.jar:$a/asm-tree/9.9/asm-tree-9.9.jar:$c/mall-portal/cache/m2/org/ow2/asm/asm-analysis/9.2/asm-analysis-9.2.jar"
"$j/javac" -proc:none -sourcepath '' -d "$s/visitor" -cp "$cp" "$d/Catalogue.java"
for n in portal shenyu eladmin; do
 "$j/java" -Xmx1800m -XX:ActiveProcessorCount=3 -cp "$s/visitor:$cp" review.Catalogue "$s/$n/BOOT-INF/lib" "$s/$n/observations.tsv" > "$s/$n/consumers.tsv"
done
