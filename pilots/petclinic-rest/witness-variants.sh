#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# Witness boots of spring-petclinic-rest for the wiring check (target T8):
# the reference configuration and the four the first review compared
# (docs/reviews/gen-review.md, "T8, demonstration"). PostgreSQL 18.3 in
# a container labelled jago-gen, loaded with the suite's schema and data,
# removed at the end. Usage, from the repository root:
#
#   JAGO_INPUTS=<census inputs> pilots/petclinic-rest/witness-variants.sh [config...]
#
# With configuration names, only those are witnessed (reference,
# open-in-view-true, virtual-threads, management-port, security-off).
#
# JAGO_INPUTS is the directory holding spring-petclinic-rest/src/target/
# spring-petclinic-rest-4.0.2.jar (pilots/README.md says how to make it).
# Writes facts/variants/<name>.json beside this script.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
: "${JAGO_INPUTS:?set JAGO_INPUTS to the census inputs}"
jar="$JAGO_INPUTS/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"
work="$(scratch-root)/jago-gen-petclinic-witness"
rm -rf "$work"
mkdir -p "$work" "$here/facts/variants"
# JAGO_BIN names a jago to use; otherwise one is built from this tree.
jago="${JAGO_BIN:-$work/jago}"
[ -n "${JAGO_BIN:-}" ] || (cd "$repo" && GOWORK=off go build -o "$work/jago" ./cmd/jago)
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"

name="jago-gen-petclinic-$$"
docker run -d --rm --name "$name" --label jago-gen=1 -e POSTGRES_DB=petclinic -e POSTGRES_USER=petclinic \
    -e POSTGRES_PASSWORD=petclinic -p 127.0.0.1::5432 postgres:18.3 >/dev/null
trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT
port="$(docker port "$name" 5432/tcp | head -1 | sed 's/.*://')"
for _ in $(seq 60); do
    docker exec "$name" pg_isready -U petclinic -d petclinic >/dev/null 2>&1 && break
    sleep 1
done
sleep 2
# The image restarts its server once after initialising the database:
# retry the first statement until the final server accepts it.
for _ in $(seq 60); do
    docker exec "$name" psql -q -U petclinic -d petclinic -c 'select 1' >/dev/null 2>&1 && break
    sleep 2
done
for f in schema.sql data.sql; do
    docker exec -i "$name" psql -q -v ON_ERROR_STOP=1 -U petclinic -d petclinic < "$repo/corpus/suites/spring-petclinic-rest/$f" >/dev/null
done
export POSTGRES_URL="jdbc:postgresql://127.0.0.1:$port/petclinic" POSTGRES_USER=petclinic POSTGRES_PASS=petclinic

# The JSON types the manifest's describe list names (jago.yaml): what
# converted code writes as JSON where the witness cannot see it from a
# handler's signature.
describe=()
while read -r t; do
    [ -n "$t" ] && describe+=(-describe "$t")
done < <(sed -n '/^describe:/,/^[^ -]/s/^  - *//p' "$here/jago.yaml")

only=" $* "
witness() {
    local config="$1"
    shift
    if [ "$only" != "  " ] && [[ "$only" != *" $config "* ]]; then
        return
    fi
    echo "witness $config"
    "$jago" witness -work "$work/$config" -config "$config" -timeout 45m ${describe[@]+"${describe[@]}"} \
        -o "$here/facts/variants/$config.json" "$jar" \
        --spring.profiles.active=postgres,jdbc --spring.docker.compose.enabled=false \
        --spring.sql.init.mode=never --server.port=0 "$@"
}

witness reference --petclinic.security.enable=true
witness open-in-view-true --petclinic.security.enable=true --spring.jpa.open-in-view=true
witness virtual-threads --petclinic.security.enable=true --spring.threads.virtual.enabled=true
witness management-port --petclinic.security.enable=true --management.server.port=9090
witness security-off --petclinic.security.enable=false
rm -rf "$work"
echo done
