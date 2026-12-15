#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# Runs CatalogProbe once (a second process with its own driver, as in a
# hybrid stand), then the service. Usage:
#   run.sh JDBC_URL USER PASSWORD SQL -- COMMAND...
set -euo pipefail
url=$1 user=$2 password=$3 sql=$4
shift 4
[[ $1 == -- ]] || { echo "usage: run.sh URL USER PASSWORD SQL -- COMMAND..." >&2; exit 2; }
shift
here=$(cd "$(dirname "$0")" && pwd)
jar=$(ls "$here"/../build/pgjdbc/postgresql-*.jar | head -n 1)
"${JAVA_HOME:?}/bin/java" -cp "$jar" "$here/CatalogProbe.java" "$url" "$user" "$password" "$sql"
exec "$@"
