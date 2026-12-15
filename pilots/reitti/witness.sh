#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# The witness boot of reitti's reference configuration "default"
# (jago.yaml): the census jar booted under jago witness with JDK 25
# against PostGIS 17-3.5 (imresamu/postgis:17-3.5-alpine, an arm64 build) and Redis 7 (redis:7-alpine) in containers labelled jago-gen,
# on the ports jago.yaml names, removed at the end. Usage, from the
# repository root:
#
#   JAGO_INPUTS=<census inputs> JAGO_JDK25=<a JDK 25 home> pilots/reitti/witness.sh
#
# With no arguments, writes facts/default.json beside this script.
# --redis-off FILE writes the one-key control to a fresh scratch file.
# JAGO_BIN names a jago to use. Otherwise one is built from this tree.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
: "${JAGO_INPUTS:?set JAGO_INPUTS to the census inputs}"
: "${JAGO_JDK25:?set JAGO_JDK25 to a JDK 25 home}"
jar="$JAGO_INPUTS/reitti/src/target/reitti-app.jar"
config=default
out="$here/facts/default.json"
args=(--server.port=0)
if [[ $# -ne 0 ]]; then
    [[ $# -eq 2 && "$1" == --redis-off && ! -e "$2" ]] || exit 2
    config=redis-off
    out="$2"
    args+=(--spring.data.redis.repositories.enabled=false)
fi
work="$(mktemp -d "$(scratch-root)/jago-gen-reitti-witness.XXXXXXXX")"
trap 'rm -rf "${work:?}"' EXIT
jago="${JAGO_BIN:-$work/jago}"
[ -n "${JAGO_BIN:-}" ] || (cd "$repo" && GOWORK=off go build -o "$work/jago" ./cmd/jago)

pg="jago-gen-reitti-pg-$$"
redis="jago-gen-reitti-redis-$$"
trap 'docker rm -f "$pg" "$redis" >/dev/null 2>&1 || true; rm -rf "${work:?}"' EXIT
docker run -d --rm --name "$pg" --label jago-gen=1 -e POSTGRES_DB=reittidb -e POSTGRES_USER=reitti \
    -e POSTGRES_PASSWORD=reitti -p 127.0.0.1:25432:5432 imresamu/postgis:17-3.5-alpine >/dev/null
docker run -d --rm --name "$redis" --label jago-gen=1 -p 127.0.0.1:25479:6379 redis:7-alpine >/dev/null
for _ in $(seq 90); do
    docker exec "$pg" pg_isready -U reitti -d reittidb >/dev/null 2>&1 && break
    sleep 1
done
sleep 3

JAVA_HOME="$JAGO_JDK25" JAGO_JAVA_HOME="$JAGO_JDK25" "$jago" witness -work "$work/boot" -config "$config" -timeout 45m \
    -o "$out" "$jar" \
    --spring.datasource.url=jdbc:postgresql://127.0.0.1:25432/reittidb \
    --spring.datasource.username=reitti --spring.datasource.password=reitti \
    --spring.data.redis.host=127.0.0.1 --spring.data.redis.port=25479 \
    "${args[@]}"
echo done
