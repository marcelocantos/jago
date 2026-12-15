#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# The generated-value checks on a reference of one case, transfer-ok, which
# generates one transfer id and one instant (the T2 second review's
# findings 2 and 3: on such a reference a constant UUID, a clock a second
# late and whole-second instants all passed). A fresh JVM of the same build
# must pass; each wrong clock and each wrong id generator must be reported
# on transfer-ok. Run from the repository root through
# `make oracle-selftest-single`.
set -euo pipefail

parent=${1:?usage: selftest-single.sh PARENT-DIRECTORY}
bin=${ORACLE_BIN:-bin/jago-oracle}
fx=oracle/fixture/ledger
suite=$fx/suite.yaml

mkdir -p "$parent"
dir=$(mktemp -d "$parent/jago-oracle-single.XXXXXX")
echo "oracle-selftest-single: working in $dir"

"$bin" record --suite "$suite" --stand "$fx/stand-jvm.yaml" --out "$dir/ref" --case transfer-ok
"$bin" noise --suite "$suite" --stand "$fx/stand-jvm.yaml" --ref "$dir/ref" --out "$dir/noise.json"

echo "oracle-selftest-single: replaying a fresh JVM of the same build (must show no difference)"
"$bin" replay --suite "$suite" --stand "$fx/stand-jvm.yaml" --ref "$dir/ref" \
	--noise "$dir/noise.json" --report "$dir/replay.json" < /dev/null > "$dir/replay.txt" || {
	cat "$dir/replay.txt"
	echo "oracle-selftest-single: FAIL: a fresh JVM of the same build was not judged identical"
	exit 1
}
grep -E '^(PASS|second candidate run|precision of generated instants|result)' "$dir/replay.txt"
# The report must say what it did not compare, per varying position.
"$bin" show "$dir/replay.json" | grep -E 'residual: window' | head -n 3

for name in clock-plus1s clock-early clock-truncate uuid-fixed uuid-derived; do
	echo "oracle-selftest-single: replaying negative control $name (must differ on transfer-ok)"
	rc=0
	"$bin" replay --suite "$suite" --stand "$fx/stand-negative-$name.yaml" --ref "$dir/ref" \
		--noise "$dir/noise.json" --report "$dir/negative-$name.json" < /dev/null > "$dir/negative-$name.txt" || rc=$?
	if [[ $rc -ne 1 ]]; then
		cat "$dir/negative-$name.txt"
		echo "oracle-selftest-single: FAIL: negative control $name exited $rc, expected 1"
		exit 1
	fi
	grep -E '^(FAIL|ERROR|result)|^      channel|^        (expected|actual|note):' "$dir/negative-$name.txt" | head -n 6
	"$bin" expect --report "$dir/negative-$name.json" --case transfer-ok --channel http < /dev/null
done

case $dir in
"$parent"/jago-oracle-single.*) rm -r -- "$dir" ;;
esac
echo "oracle-selftest-single: PASS"
