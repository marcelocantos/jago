#!/usr/bin/env bash
set -euo pipefail
d=$(cd "$(dirname "$0")" && pwd)
root=$(scratch-root)
s="$root/jago-review-t4r16-data" w="$root/jago-review-t4r16" c="$root/jago-census"
j="$(/usr/libexec/java_home -v 21)/bin"
asm="$c/reitti/cache/m2/org/ow2/asm/asm/9.9/asm-9.9.jar"
mkdir -p "$s/audit"
cd "$s/audit"
"$j/javac" -cp "$asm" -d . "$d/Audit.java"
"$HOME/.py/bin/python" -c 'import sys,yaml; print(*yaml.safe_load(open(sys.argv[1]))["ordinary_annotations"],sep="\n")' "$w/packs/catalog.yaml" > ordinary.txt
while read -r name path; do
    "$j/java" -XX:ActiveProcessorCount=2 -Xmx600m -cp ".:$asm" Audit "$path" ordinary.txt > "$name.tsv"
done < <("$HOME/.py/bin/python" "$d/archives.py" "$c")
