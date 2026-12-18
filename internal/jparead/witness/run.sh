#!/usr/bin/env bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
jar="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"
cd "$1"
shift 2
# The class path and the hashed artifact must be the same input.
if [[ -e BOOT-INF ]]; then echo "Need a fresh witness directory" >&2; exit 1; fi
unzip -q "$jar" 'BOOT-INF/classes/*' 'BOOT-INF/lib/*'
# Private PostgreSQL. Only apps validating migration history need an init script.
docker image inspect postgres:16 >/dev/null
db="$(docker run --rm -d --pull=never -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=jago_fixture postgres:16)"
trap 'docker rm -fv "$db" >/dev/null' EXIT
addr="$(docker port "$db" 5432/tcp)"
cp="BOOT-INF/classes:BOOT-INF/lib/*"
adapter=Jackson3
if [[ -f BOOT-INF/lib/spring-data-jpa-3.5.13.jar ]]; then adapter=Jackson2; fi
extra=()
if [[ -f BOOT-INF/lib/jaxb-runtime-4.0.9.jar && -f BOOT-INF/lib/jaxb-core-4.0.9.jar ]]; then
    extra+=("$src/XmlRead.java")
fi
if [[ -f BOOT-INF/lib/thymeleaf-spring6-3.1.7.RELEASE.jar && -f BOOT-INF/lib/thymeleaf-3.1.7.RELEASE.jar && -f BOOT-INF/lib/attoparser-2.0.10.RELEASE.jar ]]; then
    extra+=("$src/ViewCompiler.java" "$src/EmptyForm.java" "$src/SymbolicView.java")
fi
javac -proc:none -cp "$cp" -d . "$src/../../jpawrite/witness/WriteWitness.java" "$src/ReadWitness.java" "$src/GraphRead.java" "$src/ReadContract.java" "$src/ReadExtensions.java" "$src/DeclaredRead.java" "$src/PageView.java" "$src/$adapter.java" ${extra[@]+"${extra[@]}"}
# The bootstrap server accepts Unix sockets before the final TCP server starts.
timeout 60 docker exec "$db" sh -c 'until pg_isready -q -h 127.0.0.1 -U postgres; do sleep 0.2; done'
if [[ -n "${JAGO_WITNESS_INIT:-}" ]]; then
    docker exec -i "$db" psql -1 -q -v ON_ERROR_STOP=1 -U postgres < "$JAGO_WITNESS_INIT" >/dev/null
fi
java -XX:TieredStopAtLevel=1 -Dapp.jar="$jar" -cp ".:$cp" ReadWitness \
    --server.port=0 --server.address=127.0.0.1 \
    --spring.docker.compose.enabled=false --spring.sql.init.mode=never \
    "--spring.datasource.url=jdbc:postgresql://$addr/postgres" \
    --spring.datasource.username=postgres --spring.datasource.password=jago_fixture "$@"
