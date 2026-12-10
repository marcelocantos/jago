#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
work=$1 census=$2
j="$(/usr/libexec/java_home -v 21)/bin"
mkdir -p "$work/scantrace/classes"
cd "$work/scantrace"
cp "$census/reitti/cache/m2/org/ow2/asm/asm/9.9/asm-9.9.jar" asm.jar
"$j/javac" -proc:none -sourcepath '' --release 8 -cp asm.jar -d classes "$here/ScanTrace.java" "$here/UsedCalls.java"
printf 'Premain-Class: review.ScanTrace\nClass-Path: asm.jar\n' > manifest
"$j/jar" cfm trace.jar manifest -C classes .
