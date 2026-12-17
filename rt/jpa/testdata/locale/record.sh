#!/usr/bin/env bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# Re-record corpus.tsv from Spring's parseLocale and the JDK's Locale.
# Usage: record.sh APP.jar (a Boot jar with spring-core under BOOT-INF/lib)
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
unzip -q -o -d "$work" "$1" 'BOOT-INF/lib/spring-core-*.jar'
core="$(ls "$work"/BOOT-INF/lib/spring-core-*.jar)"
{
    printf '# %s, %s\n' "$(basename "$core")" "$(java -XshowSettings:properties -version 2>&1 | sed -n 's/^ *java.runtime.version = //p')"
    java -cp "$core" "$here/Record.java"
} > "$here/corpus.tsv"
