#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# Two complete self-tests at once, as happens when several parties use the
# oracle on one machine. Both must pass. Run from the repository root
# through `make oracle-selftest-concurrent`.
set -euo pipefail

parent=${1:?usage: selftest-concurrent.sh PARENT-DIRECTORY}
mkdir -p "$parent"
logs=$(mktemp -d "$parent/jago-oracle-concurrent.XXXXXX")
echo "oracle-selftest-concurrent: logs in $logs"

oracle/selftest.sh "$parent" < /dev/null > "$logs/a.log" 2>&1 &
a=$!
oracle/selftest.sh "$parent" < /dev/null > "$logs/b.log" 2>&1 &
b=$!
ra=0
rb=0
wait "$a" || ra=$?
wait "$b" || rb=$?
for x in a b; do
	echo "--- run $x"
	grep -E '^(oracle-selftest|selfcheck|result|expected difference|FAIL|ERROR)' "$logs/$x.log" || true
done
if [[ $ra -ne 0 || $rb -ne 0 ]]; then
	echo "oracle-selftest-concurrent: FAIL (run a exited $ra, run b exited $rb; logs in $logs)"
	exit 1
fi
case $logs in
"$parent"/jago-oracle-concurrent.*) rm -r -- "$logs" ;;
esac
echo "oracle-selftest-concurrent: PASS"
