#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# The wiring check (target T8) of spring-petclinic-rest on the built
# binary, over the five witness boots of witness-variants.sh: the
# reference build (jago.yaml) and the experiment (experiment-jpa-tm,
# -provisional, in-process if it has no binary). Writes
# reports/t8-wiring.json and reports/t8-wiring-experiment.json. Usage,
# from the repository root:
#
#   JAGO_INPUTS=<census inputs> pilots/petclinic-rest/wiringcheck.sh
set -uo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
: "${JAGO_INPUTS:?set JAGO_INPUTS to the census inputs}"
jago="${JAGO_BIN:-}"
if [ -z "$jago" ]; then
    jago="$(scratch-root)/jago-gen-petclinic-check/jago"
    mkdir -p "$(dirname "$jago")"
    (cd "$repo" && GOWORK=off go build -o "$jago" ./cmd/jago) || exit 1
fi
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
facts=()
for c in reference open-in-view-true virtual-threads management-port security-off; do
    facts+=("$here/facts/variants/$c.json")
done

"$jago" build "$here/jago.yaml" || exit 1
"$jago" wiringcheck -bin "$JAGO_INPUTS/jago-out/petclinic/bin/petclinic" -o "$here/reports/t8-wiring.json" "$here/jago.yaml" "${facts[@]}"
echo "reference build: wiringcheck exit $?"
"$jago" wiringcheck -provisional -o "$here/reports/t8-wiring-experiment.json" "$here/experiment-jpa-tm/jago.yaml" "${facts[@]}"
echo "experiment, in-process: wiringcheck exit $?"
