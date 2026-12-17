#!/usr/bin/env bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# Re-record a corpus from Spring's parseLocale and the JDK's Locale.
# Usage: record.sh APP.jar [OUT] (a Boot jar with spring-core under BOOT-INF/lib;
# OUT defaults to corpus.tsv, the Boot 4 line; corpus-spring6.tsv is Boot 3)
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
unzip -q -o -d "$work" "$1" 'BOOT-INF/lib/spring-core-*.jar'
core="$(ls "$work"/BOOT-INF/lib/spring-core-*.jar)"
{
    printf '# %s, %s\n' "$(basename "$core")" "$(java -XshowSettings:properties -version 2>&1 | sed -n 's/^ *java.runtime.version = //p')"
    java -cp "$core" "$here/Record.java"
} > "$here/${2:-corpus.tsv}"
