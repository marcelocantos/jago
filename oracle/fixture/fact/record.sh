#!/usr/bin/env bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

fixture="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$fixture/../../.." && pwd)"
revision=03060d0a916403dc91de0089a086260e95c4b6f6
export JAVA_HOME="${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}"
export GOWORK=off

scratch="$(scratch-root)"
run="$(mktemp -d "$scratch/jago-fact-record.XXXXXXXX")"
echo "FACT run directory: $run"

src="$run/fact-api"
git init -q "$src"
git -C "$src" fetch -q --depth=1 https://github.com/hmcts/fact-api "$revision"
git -C "$src" -c advice.detachedHead=false checkout -q --detach FETCH_HEAD

# Flyway can run the upstream COPY migrations over a direct PostgreSQL
# connection. Dump the migrated database as SQL statements the oracle can
# execute when it creates the template for its per-case databases.
# Sweep leftover labelled containers whose owner has gone, then start
# one `jago-oracle clean` can find.
docker ps -aq --filter label=jago-oracle --format '{{.ID}} {{.Label "jago-oracle.pid"}}' |
    while read -r id pid; do
        if [ -n "$id" ] && { [ -z "$pid" ] || ! kill -0 "$pid" 2>/dev/null; }; then
            docker rm -f -v "$id" >/dev/null
        fi
    done
container="$(docker run --rm -d -p 127.0.0.1::5432 \
    --label jago-oracle --label "jago-oracle.pid=$$" \
    -e POSTGRES_USER=fact -e POSTGRES_PASSWORD=fact -e POSTGRES_DB=fact postgres:16)"
trap 'docker stop "$container" >/dev/null' EXIT
port="$(docker port "$container" 5432/tcp)"
export FLYWAY_URL="jdbc:postgresql://$port/fact" FLYWAY_USER=fact FLYWAY_PASSWORD=fact

(
    cd "$src"
    ./gradlew --no-daemon --gradle-user-home "$run/gradle" \
        "-Dmaven.repo.local=$run/m2" -I "$fixture/classpath.gradle" bootJar jagoClasspath flywayMigrate
)
cp "$fixture/suite.yaml" "$fixture/stand-jvm.yaml" "$run/"
docker exec "$container" pg_dump -U fact --no-owner --no-privileges --inserts fact |
    sed '/^\\restrict /d; /^\\unrestrict /d' > "$run/seed.sql"

export FACT_JAR="$src/build/libs/fact-api.jar"
cd "$repo"
go build -o "$run/jago-oracle" ./oracle/cmd/jago-oracle
"$run/jago-oracle" record --suite "$run/suite.yaml" --stand "$run/stand-jvm.yaml" --out "$run/reference"
