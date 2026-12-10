#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# End-to-end self-test of the oracle on its fixture (acceptance items 1
# and 3 of docs/design/oracle.md). Run from the repository root through
# `make oracle-selftest`. It works in a fresh directory under PARENT and
# removes it on success; on failure it keeps it for inspection.
set -euo pipefail

parent=${1:?usage: selftest.sh PARENT-DIRECTORY}
bin=${ORACLE_BIN:-bin/jago-oracle}
fx=oracle/fixture/ledger
suite=$fx/suite.yaml

mkdir -p "$parent"
dir=$(mktemp -d "$parent/jago-oracle-selftest.XXXXXX")
echo "oracle-selftest: working in $dir"

"$bin" record --suite "$suite" --stand "$fx/stand-jvm.yaml" --out "$dir/ref"
"$bin" noise --suite "$suite" --stand "$fx/stand-jvm.yaml" --ref "$dir/ref" --out "$dir/noise.json"
if ! "$bin" selfcheck --suite "$suite" --ref "$dir/ref" --noise "$dir/noise.json" > "$dir/selfcheck.txt"; then
	grep -v '^ok' "$dir/selfcheck.txt" || true
	echo "oracle-selftest: FAIL: the comparator missed a mutation (see $dir/selfcheck.txt)"
	exit 1
fi
tail -n 1 "$dir/selfcheck.txt"

echo "oracle-selftest: replaying a fresh JVM of the same build (must show no difference)"
"$bin" replay --suite "$suite" --stand "$fx/stand-jvm.yaml" --ref "$dir/ref" \
	--noise "$dir/noise.json" --report "$dir/replay.json"

echo "oracle-selftest: replaying the negative control (must show differences)"
rc=0
"$bin" replay --suite "$suite" --stand "$fx/stand-negative.yaml" --ref "$dir/ref" \
	--noise "$dir/noise.json" --report "$dir/negative.json" || rc=$?
if [[ $rc -ne 1 ]]; then
	echo "oracle-selftest: FAIL: the negative control exited $rc, expected 1 (differences found)"
	exit 1
fi
"$bin" expect --report "$dir/negative.json" --case transfer-insufficient-funds --channel http

# Optional: one negative control per further channel, each started from the
# same build with a property that changes behaviour on that channel.
if [[ ${ORACLE_EXTRA_NEGATIVES:-0} == 1 ]]; then
	while read -r name case channel; do
		echo "oracle-selftest: replaying negative control $name (must differ on $channel in $case)"
		rc=0
		"$bin" replay --suite "$suite" --stand "$fx/stand-negative-$name.yaml" --ref "$dir/ref" \
			--noise "$dir/noise.json" --report "$dir/negative-$name.json" < /dev/null > "$dir/negative-$name.txt" || rc=$?
		if [[ $rc -ne 1 ]]; then
			cat "$dir/negative-$name.txt"
			echo "oracle-selftest: FAIL: negative control $name exited $rc, expected 1"
			exit 1
		fi
		grep -E '^(FAIL|ERROR|result)' "$dir/negative-$name.txt"
		"$bin" expect --report "$dir/negative-$name.json" --case "$case" --channel "$channel" < /dev/null
	done <<-'END'
		nocache stale-read sql
		isolation transfer-ok tx
		partitioner transfer-ok message
		riskpath transfer-ok outbound
	END
fi

# Positive control: events published 600ms after commit, on another
# thread. The oracle must wait for them; the replay must pass.
if [[ ${ORACLE_EXTRA_NEGATIVES:-0} == 1 ]]; then
	echo "oracle-selftest: replaying the late-event control (must show no difference)"
	"$bin" replay --suite "$suite" --stand "$fx/stand-late-event.yaml" --ref "$dir/ref" \
		--noise "$dir/noise.json" --report "$dir/late-event.json" < /dev/null > "$dir/late-event.txt" || {
		cat "$dir/late-event.txt"
		echo "oracle-selftest: FAIL: the late-event control was not judged identical"
		exit 1
	}
	tail -n 1 "$dir/late-event.txt"
fi

# Only the directory this run created with mktemp.
case $dir in
"$parent"/jago-oracle-selftest.*) rm -r -- "$dir" ;;
esac
echo "oracle-selftest: PASS"
