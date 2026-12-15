#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

: "${JAGO_INPUTS:?set JAGO_INPUTS to the census directory}"
commit="$(git rev-parse --verify HEAD)"
tree="$(git rev-parse "$commit^{tree}")"
printf 'lifecycle gate commit=%s tree=%s\n' "$commit" "$tree"
if [[ "${JAGO_GATE_COMMIT:-$commit}" != "$commit" ]]; then
    echo "requested commit differs from HEAD" >&2
    exit 1
fi
git diff --exit-code "$commit" -- cvfile scripts/sweep-lifecycle.sh
work="$(mktemp -d "$(scratch-root)/jago-sweep-gate.XXXXXXXX")"
trap 'rm -rf "${work:?}"' EXIT
git archive --format=tar --output="$work/source.tar" "$commit"
mkdir "$work/source"
tar -xf "$work/source.tar" -C "$work/source"
(
    cd "$work/source"
    export GOWORK=off GOMAXPROCS=2 TMPDIR="$work"
    export JAVA_TOOL_OPTIONS="-XX:ActiveProcessorCount=2"
    export GRADLE_OPTS="-Dorg.gradle.workers.max=2"
    export JAGO_LIFECYCLE_INPUTS="$JAGO_INPUTS" JAGO_SPRING5_INPUTS="$JAGO_INPUTS"
    go vet -p 2 ./internal/sweep ./internal/witness ./internal/build ./cmd/jago
    go test -p 1 -count=1 -v -timeout 30m ./internal/sweep
    go test -p 1 -count=1 -v -timeout 30m -run '^TestLifecycle' ./internal/witness ./internal/build ./cmd/jago
)
if [[ "$(git rev-parse HEAD)" != "$commit" ]]; then
    echo "HEAD moved during the lifecycle gate" >&2
    exit 1
fi
printf 'lifecycle gate passed commit=%s tree=%s\n' "$commit" "$tree"
