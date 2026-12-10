#!/usr/bin/env bash
set -euo pipefail
d=$(cd "$(dirname "$0")" && pwd)
root=$(scratch-root)
s="$root/jago-review-t4r15-data" w="$root/jago-review-t4r15" a="$root/jago-census/reitti/cache/m2/org/ow2/asm"
j="$(/usr/libexec/java_home -v 21)/bin" cp="$a/asm/9.9/asm-9.9.jar:$a/asm-tree/9.9/asm-tree-9.9.jar"
"$j/javac" -proc:none -sourcepath '' -d "$s/visitor" -cp "$cp" "$d/CatalogueSeeds.java"
for n in portal shenyu eladmin; do
 cd "$s/$n"
 "$j/java" -cp "$s/visitor:$cp:BOOT-INF/lib/*" review.CatalogueSeeds consumers.tsv probes.jar > probes.tsv
 GOMAXPROCS=3 "$w/bin/jago" sweep -o probe-report.json probes.jar BOOT-INF/lib/*.jar
done
