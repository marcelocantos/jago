#!/bin/sh
# Writes boot-<line>.jsonl: how the PathPatternParser of one recorder build
# reads the patterns in patterns.txt. Usage: record.sh <recorder lib dir> <line>
set -eu
here=$(cd "$(dirname "$0")" && pwd)
java -cp "$1/*" "$here/PathVariables.java" "$here/patterns.txt" > "$here/boot-$2.jsonl"
