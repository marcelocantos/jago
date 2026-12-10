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

# ORACLE_LOAD=1: a deliberate load beside the two self-tests, so the gate
# shows the oracle does not depend on a quiet machine. ORACLE_LOAD_CPU
# processes spin (8 by default); ORACLE_LOAD_IO loops each write 512 MiB
# of zeros, sync it, read it back and delete it, over and over (2 by
# default). Zeros, not random data: a loop rewriting files with random
# bytes looks like ransomware to endpoint security, which then refused
# this script's file access (10 December 2026). All are stopped when the
# self-tests end.
loaders=()
stop_load() {
	for p in ${loaders[@]+"${loaders[@]}"}; do
		kill "$p" 2> /dev/null || true
	done
	rm -f "$logs"/load-*.bin
}
trap stop_load EXIT
if [[ ${ORACLE_LOAD:-0} == 1 ]]; then
	cpu=${ORACLE_LOAD_CPU:-8}
	io=${ORACLE_LOAD_IO:-2}
	echo "oracle-selftest-concurrent: load beside the runs: $cpu spinning processes, $io write-sync-read loops of 512 MiB"
	for ((i = 0; i < cpu; i++)); do
		(while :; do :; done) &
		loaders+=($!)
	done
	for ((i = 0; i < io; i++)); do
		(while :; do
			dd if=/dev/zero of="$logs/load-$i.bin" bs=1m count=512 2> /dev/null
			sync
			dd if="$logs/load-$i.bin" of=/dev/null bs=1m 2> /dev/null
			rm -f "$logs/load-$i.bin"
		done) &
		loaders+=($!)
	done
	uptime
fi

oracle/selftest.sh "$parent" < /dev/null > "$logs/a.log" 2>&1 &
a=$!
oracle/selftest.sh "$parent" < /dev/null > "$logs/b.log" 2>&1 &
b=$!
ra=0
rb=0
wait "$a" || ra=$?
wait "$b" || rb=$?
if [[ ${ORACLE_LOAD:-0} == 1 ]]; then
	uptime
fi
stop_load
for x in a b; do
	echo "--- run $x"
	grep -E '^(oracle-selftest|selfcheck|result|expected difference|PASS|FAIL|ERROR|jago-oracle: broker-down|second candidate run|precision)' "$logs/$x.log" || true
done
if [[ $ra -ne 0 || $rb -ne 0 ]]; then
	echo "oracle-selftest-concurrent: FAIL (run a exited $ra, run b exited $rb; logs in $logs)"
	exit 1
fi
case $logs in
"$parent"/jago-oracle-concurrent.*) rm -r -- "$logs" ;;
esac
echo "oracle-selftest-concurrent: PASS"
