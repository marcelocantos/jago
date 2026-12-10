#!/bin/sh
# Run from the frozen checkout; .review/seeds contains seeds 101..140.
set -eu
export GOWORK=off
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export JAGO_JAVA_HOME="$JAVA_HOME"
unset JAGO_JAVA25_HOME
export TMPDIR="$PWD/.review/tmp"
make translate-gen-check > .review/genuine.log 2>&1
make translate-diff > .review/replay.log 2>&1
export JAGO_GEN_TRACES="$PWD/.review/seeds"
make translate-gen-record > .review/seeds-record.log 2>&1
GOWORK=off go test -v -count=1 -timeout=45m -run '^TestGenerators$' ./internal/translate/ > .review/seeds-replay.log 2>&1
