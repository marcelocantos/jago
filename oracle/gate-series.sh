#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# The oracle's gate series as one job (make oracle-gate-series): five runs
# of the concurrent self-test, two of them beside a deliberate load, and
# the full self-test, one after another (the machine is shared: one heavy
# process at a time, at the owner's request of 11 December 2026). Stops at
# the first failure. Run from the repository root after make
# oracle-fixture oracle-bin. ORACLE_LOAD_CPU and ORACLE_LOAD_IO size the
# deliberate load of the loaded runs (4 and 1 here).
set -uo pipefail

parent=${1:?usage: gate-series.sh PARENT-DIRECTORY}
mkdir -p "$parent"
logs=$(mktemp -d "$parent/jago-oracle-gates.XXXXXX")
echo "oracle-gate-series: logs in $logs"
failed=0

run() { # name, then the command
	local name=$1
	shift
	echo "oracle-gate-series: $(date +%H:%M:%S) start $name"
	if "$@" < /dev/null > "$logs/$name.log" 2>&1; then
		echo "oracle-gate-series: $(date +%H:%M:%S) PASS $name"
	else
		echo "oracle-gate-series: $(date +%H:%M:%S) FAIL $name (exit $?; log $logs/$name.log)"
		return 1
	fi
}

plain() { run "$1" oracle/selftest-concurrent.sh "$parent"; }
loaded() {
	run "$1" env ORACLE_LOAD=1 ORACLE_LOAD_CPU="${ORACLE_LOAD_CPU:-4}" ORACLE_LOAD_IO="${ORACLE_LOAD_IO:-1}" \
		oracle/selftest-concurrent.sh "$parent"
}
full() {
	run "$1" env ORACLE_EXTRA_NEGATIVES=1 oracle/selftest.sh "$parent" &&
		run "$1-single" oracle/selftest-single.sh "$parent"
}

plain gate-1 && loaded gate-2-loaded && plain gate-3 && loaded gate-4-loaded && plain gate-5 && full full || failed=1

for f in "$logs"/*.log; do
	echo "--- $(basename "$f" .log)"
	grep -E '^(oracle-selftest-concurrent|--- run|oracle-selftest:|oracle-selftest-single:|selfcheck:|result|expected difference)' "$f" || true
done
if [[ $failed -ne 0 ]]; then
	echo "oracle-gate-series: FAIL (logs in $logs)"
	exit 1
fi
echo "oracle-gate-series: PASS (logs in $logs)"
