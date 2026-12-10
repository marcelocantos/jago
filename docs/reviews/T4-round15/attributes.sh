#!/usr/bin/env bash
set -euo pipefail
root=$(scratch-root)
s="$root/jago-review-t4r15-data" c="$root/jago-census"
j="$(/usr/libexec/java_home -v 21)/bin"
asm="$c/reitti/cache/m2/org/ow2/asm"
cp="$asm/asm/9.9/asm-9.9.jar:$asm/asm-tree/9.9/asm-tree-9.9.jar:$asm/asm-commons/9.9/asm-commons-9.9.jar"
for n in portal shenyu; do
 cd "$s/$n"
 "$j/java" -XX:ActiveProcessorCount=3 -cp "$s/visitor:$cp:BOOT-INF/classes:BOOT-INF/lib/*" review.Attributes BOOT-INF/classes > attrs.tsv
 "$j/java" -XX:ActiveProcessorCount=3 -cp "$s/visitor:$cp:BOOT-INF/classes:BOOT-INF/lib/*" review.Extensions modules.tsv > extensions.tsv
done
