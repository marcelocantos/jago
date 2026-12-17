#!/usr/bin/env bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)/witness/VetsWitness.java"
cd "$1"
# Private empty PostgreSQL. No schema, seed data or recorded requests.
db="$(docker run --rm -d --pull=never -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=petclinic postgres:16)"
trap 'docker rm -fv "$db" >/dev/null' EXIT
addr="$(docker port "$db" 5432/tcp)"
cp="BOOT-INF/classes:BOOT-INF/lib/*"
javac -proc:none -cp "$cp" -d . "$src"
# The bootstrap server accepts Unix sockets before the final TCP server starts.
timeout 60 docker exec "$db" sh -c 'until pg_isready -q -h 127.0.0.1 -U postgres; do sleep 0.2; done'
java -XX:TieredStopAtLevel=1 -cp ".:$cp" VetsWitness \
    --server.port=0 --server.address=127.0.0.1 --spring.profiles.active=postgres \
    --spring.docker.compose.enabled=false --spring.sql.init.mode=never \
    "--spring.datasource.url=jdbc:postgresql://$addr/postgres" \
    --spring.datasource.username=postgres --spring.datasource.password=petclinic
