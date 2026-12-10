#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# The oracle's gate series as one job (make oracle-gate-series): five runs
# of the concurrent self-test, two of them beside a deliberate load, and
# the full self-test, in three waves of two so the machine is not swamped.
# Every run is reported; the series fails if any run failed. Run from the
# repository root after make oracle-fixture oracle-bin.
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
loaded() { run "$1" env ORACLE_LOAD=1 oracle/selftest-concurrent.sh "$parent"; }
full() {
	run "$1" env ORACLE_EXTRA_NEGATIVES=1 oracle/selftest.sh "$parent" &&
		run "$1-single" oracle/selftest-single.sh "$parent"
}

# Each wave runs two things at once and waits for both.
wave() {
	"$1" "$2" &
	local a=$!
	"$3" "$4" &
	local b=$!
	wait "$a" || failed=1
	wait "$b" || failed=1
}

wave plain gate-1 loaded gate-2-loaded
wave plain gate-3 loaded gate-4-loaded
wave plain gate-5 full full

for f in "$logs"/*.log; do
	echo "--- $(basename "$f" .log)"
	grep -E '^(oracle-selftest-concurrent|--- run|oracle-selftest:|result)' "$f" || true
done
if [[ $failed -ne 0 ]]; then
	echo "oracle-gate-series: FAIL (logs in $logs)"
	exit 1
fi
echo "oracle-gate-series: PASS (logs in $logs)"
