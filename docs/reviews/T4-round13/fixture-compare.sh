#!/usr/bin/env bash
set -euo pipefail
work=$1 old=$2
cd "$work/fixtures"
for n in recipe boot-typeuse boot-labels-utf8 boot-labels-utf16 boot-labels-at boot-labels-above; do
    "$old" sweep -o "old-$n.json" "$n.jar"
done
"$old" sweep -o old-typeuse.json typeuse.jar BOOT-INF/lib/jspecify-*.jar
for n in labels-utf8 labels-utf16 labels-at labels-above; do
    "$old" sweep -o "old-$n.json" "$n.jar" formatters.jar BOOT-INF/lib/spring-core-*.jar
done
