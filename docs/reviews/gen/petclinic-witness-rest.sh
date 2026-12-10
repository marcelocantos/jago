#!/bin/bash
# The remaining petclinic witness boots. The first script's 4m timeout
# killed the virtual-threads boot while Hibernate was still starting.
# These use 12m. Facts stay under the scratch root.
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
    rm -rf "$out/work/$name"
    "$jago" witness -work "$out/work/$name" -config "$name" -timeout 12m \
        -o "$out/facts/$name.json" "$jar" \
        --spring.docker.compose.enabled=false \
        --spring.sql.init.mode=never \
        --server.port=0 \
        "$@"
}

# Retry: the 4m run was killed during startup.
witness virtual-threads \
    --spring.profiles.active=postgres,jdbc \
    --petclinic.security.enable=true \
    --spring.threads.virtual.enabled=true

witness security-off \
    --spring.profiles.active=postgres,jdbc \
    --petclinic.security.enable=false

# The reference properties already set open-in-view=false, so the flip
# that can change a bean is turning it on.
witness open-in-view-true \
    --spring.profiles.active=postgres,jdbc \
    --petclinic.security.enable=true \
    --spring.jpa.open-in-view=true

witness management-port \
    --spring.profiles.active=postgres,jdbc \
    --petclinic.security.enable=true \
    --management.server.port=9090

echo WITNESS_DONE
