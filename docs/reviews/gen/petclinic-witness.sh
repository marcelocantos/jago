#!/bin/bash
# Witness boots of spring-petclinic-rest for the T8 demonstration.
# PostgreSQL is the container named jago-review. Facts stay under the scratch root.
set -euo pipefail

root="$(scratch-root)"
out="$root/jago-review-gen-petclinic"
mkdir -p "$out/facts" "$out/work"
jago="$root/jago-review-gen-t9/jago"
jar="/Volumes/Storage/worktrees/jago-census/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export POSTGRES_URL="jdbc:postgresql://127.0.0.1:61442/petclinic"
export POSTGRES_USER="petclinic"
export POSTGRES_PASS="petclinic"

witness() {
    name="$1"
    shift
    echo "WITNESS $name"
    "$jago" witness -work "$out/work/$name" -config "$name" -timeout 4m \
        -o "$out/facts/$name.json" "$jar" \
        --spring.docker.compose.enabled=false \
        --spring.sql.init.mode=never \
        --server.port=0 \
        "$@"
}

witness reference \
    --spring.profiles.active=postgres,jdbc \
    --petclinic.security.enable=true

witness open-in-view \
    --spring.profiles.active=postgres,jdbc \
    --petclinic.security.enable=true \
    --spring.jpa.open-in-view=false

witness cache-simple \
    --spring.profiles.active=postgres,jdbc \
    --petclinic.security.enable=true \
    --spring.cache.type=simple

witness virtual-threads \
    --spring.profiles.active=postgres,jdbc \
    --petclinic.security.enable=true \
    --spring.threads.virtual.enabled=true

witness security-off \
    --spring.profiles.active=postgres,jdbc \
    --petclinic.security.enable=false

echo WITNESS_DONE
