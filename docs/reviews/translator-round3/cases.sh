#!/bin/sh
# Run from frozen checkout with a source directory and a short output name.
set -eu
src=$1
name=$2
export GOWORK=off TMPDIR="$PWD/.review/tmp"
export JAVA_HOME="${REVIEW_JDK:-$(/usr/libexec/java_home -v 21)}" JAGO_REVIEW_WORK="$PWD/.review/$name-work"
export JAGO_JAVA_HOME="$JAVA_HOME"
.review/harness "$src" "$PWD" "$PWD/.review/$name-out" > ".review/$name.log" 2>&1
