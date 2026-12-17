#!/usr/bin/env bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
src="$(cd "$(dirname "$0")" && pwd)"
cd "$1"
# Reuse only Boot's launcher and dependency jars, never application classes.
unzip -q "$2" 'org/springframework/boot/loader/*' 'BOOT-INF/lib/*'
# Exclude unrelated auto-configuration from the older donor application.
rm -f BOOT-INF/lib/{spring-security-,spring-cloud-,springdoc-,flyway-,resilience4j-}*.jar
shift 2
javac -proc:none -parameters -cp 'BOOT-INF/lib/*' -d BOOT-INF/classes "$src/Library.java" "$@"
printf '%s\n' 'spring.cache.type=simple' 'spring.jpa.open-in-view=false' 'spring.jpa.hibernate.ddl-auto=none' > BOOT-INF/classes/application.properties
printf '%s\n' 'Main-Class: org.springframework.boot.loader.launch.JarLauncher' \
    'Start-Class: sample.library.Library' > manifest
jar --create --file app.jar --no-compress --manifest manifest org BOOT-INF
