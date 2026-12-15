#!/usr/bin/env bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

: "${FACT_RUN:?Set FACT_RUN to the run directory printed by fact-record}"
run="$(cd "$FACT_RUN" && pwd)"
pilot="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$pilot/../.." && pwd)"
export GOWORK=off
export JAVA_HOME="${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}"
export FACT_JAR="$run/fact-api/build/libs/fact-api.jar"

# Build into a new directory so the oracle records the identity of an
# immutable candidate even if multiple replay jobs share one reference.
replay="$(mktemp -d "$(scratch-root)/jago-fact-replay.XXXXXXXX")"
echo "FACT replay directory: $replay"
export FACT_GO="$replay/fact-court-search"
export JAGO_BIN="$replay/jago"
cd "$repo"
go build -o "$FACT_GO" ./pilots/fact/courtsearch
go build -o "$JAGO_BIN" ./cmd/jago

noise="$replay/noise.json"
if [[ -n "${FACT_NOISE:-}" ]]; then
    # Reuse the controls of this JVM recording when iterating on the Go stand.
    cp "$FACT_NOISE" "$noise"
else
    "$run/jago-oracle" noise --suite "$run/suite.yaml" --stand "$run/stand-jvm.yaml" \
        --ref "$run/reference" --out "$noise"
fi
"$run/jago-oracle" replay --suite "$run/suite.yaml" --stand "$pilot/stand-go.yaml" \
    --ref "$run/reference" --noise "$noise" --report "$replay/report.json"
