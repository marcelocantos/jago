#!/usr/bin/env bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
cd "$(dirname "$0")/../.."
export GOWORK=off GOPROXY=off
export PET_JAR="${JAGO_INPUTS:-$(scratch-root)/jago-census}/spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
docker image inspect postgres:16 >/dev/null
run="$(mktemp -d "$(scratch-root)/jago-vets.XXXXXXXX")"
echo "PetClinic run: $run"
pilot=pilots/petclinic
go build -o "$run/generate" ./pilots/petclinic
"$run/generate" -jar "$PET_JAR" -check
unzip -q "$PET_JAR" 'BOOT-INF/classes/*' 'BOOT-INF/lib/*' -d "$run"
"$pilot/witness.sh" "$run"
"$run/generate" -jar "$PET_JAR" -out "$run"
JAGO_VETS_CHECK="$run" go test -count=1 -run '^TestVariants$' ./pilots/petclinic
for variant in candidate order missing; do
    (cd "$run/$variant" && go build -o "$run/$variant.bin" .)
done
cp "$pilot/suite.yaml" "$run"
cp "$run/BOOT-INF/classes/db/postgres/"{schema,data}.sql "$run"
go build -o "$run/oracle" ./oracle/cmd/jago-oracle
"$run/oracle" record --suite "$run/suite.yaml" --stand "$pilot/stand-jvm.yaml" --out "$run/ref"
"$run/oracle" noise --suite "$run/suite.yaml" --stand "$pilot/stand-jvm.yaml" --ref "$run/ref" --out "$run/noise.json"
replay() {
    PET_GO="$run/$1.bin" "$run/oracle" replay --suite "$run/suite.yaml" --stand "$pilot/stand-go.yaml" \
        --ref "$run/ref" --noise "$run/noise.json" --report "$run/$1.json"
}
replay candidate
for variant in order missing; do
    rc=0
    replay "$variant" > "$run/$variant.log" 2>&1 || rc=$?
    if [[ $rc != 1 ]]; then
        cat "$run/$variant.log" >&2
        echo "Expected a difference for $variant, got exit $rc" >&2
        exit 1
    fi
done
"$run/oracle" expect --report "$run/order.json" --case sample --channel http
# Singleton has no specialties. Only the SQL check can see the missing read.
"$run/oracle" expect --report "$run/missing.json" --case singleton --channel sql
