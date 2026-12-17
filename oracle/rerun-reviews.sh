#!/bin/bash
# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
#
# Replays the oracle's reviewers' unmodified stands and the seeded
# variants against this oracle (🎯T17, 🎯T18). Run from the repository
# root after `make oracle-bin oracle-fixture`. Each step writes into DIR:
#
#   rerun-reviews.sh ref DIR        reference of the whole suite, noise, selfcheck
#   rerun-reviews.sh controls DIR   the fixture's own T17 controls
#   rerun-reviews.sh t2 DIR         docs/reviews/T2-round3 and T2 (round 1) stands
#   rerun-reviews.sh t6-jars DIR    build the T6 variants' jars only
#   rerun-reviews.sh t6 DIR [P]     docs/reviews/T6 variants, P replays at a time
#
# REVIEW_BUILD_PAR (default 8) is how many T6 jars build at once.
#
# Every replay's exit status goes into DIR/<step>/results.tsv with what was
# expected; the step fails when any differs. Reports stay in DIR.
set -euo pipefail

step=${1:?usage: rerun-reviews.sh ref|controls|t2|t6 DIR [P]}
dir=${2:?usage: rerun-reviews.sh ref|controls|t2|t6 DIR [P]}
par=${3:-3}
build_par=${REVIEW_BUILD_PAR:-8} # T6 jar builds at a time
bin=$(pwd)/${ORACLE_BIN:-bin/jago-oracle}
fx=$(pwd)/oracle/fixture/ledger
suite=$fx/suite.yaml
reviews=$(pwd)/docs/reviews
export GRADLE_OPTS="${GRADLE_OPTS:-} -Dorg.gradle.daemon=false"
mkdir -p "$dir"
dir=$(cd "$dir" && pwd)

# subset NAME CASE...: a reference holding only these cases (the reviewers
# recorded narrow references of the cases their stands attack).
subset() {
	local name=$1
	shift
	python3 - "$dir/ref" "$dir/ref-$name" "$@" <<-'END'
		import json, os, shutil, sys
		src, dst, cases = sys.argv[1], sys.argv[2], sys.argv[3:]
		os.makedirs(os.path.join(dst, "cases"), exist_ok=True)
		m = json.load(open(os.path.join(src, "manifest.json")))
		m["cases"] = cases
		json.dump(m, open(os.path.join(dst, "manifest.json"), "w"), indent=2)
		for c in cases:
		    shutil.copy(os.path.join(src, "cases", c + ".json"), os.path.join(dst, "cases"))
	END
}

# replay OUT NAME STAND REF EXPECT [ARGS...]: one replay, its status checked
# against EXPECT (0 pass, 1 differences, 2 could not judge).
replay() {
	local out=$1 name=$2 stand=$3 ref=$4 want=$5
	shift 5
	local rc=0 start=$SECONDS
	"$bin" replay --suite "$suite" --stand "$stand" --ref "$ref" --noise "$dir/noise.json" \
		--report "$out/$name.json" "$@" < /dev/null > "$out/$name.txt" 2> "$out/$name.log" || rc=$?
	local first
	first=$(python3 - "$out/$name.json" <<-'END' 2>/dev/null || echo "-"
		import json, sys
		r = json.load(open(sys.argv[1]))
		out = []
		for c in r["cases"]:
		    if c["result"] == "pass":
		        continue
		    d = (c.get("differences") or [{}])[0]
		    out.append("%s:%s %s %s%s" % (c["case"], c["result"], d.get("channel", ""), d.get("step", ""), d.get("path", "")) if d else "%s:%s %s" % (c["case"], c["result"], c.get("error", "")[:80]))
		print("%s %d/%d/%d id=%s | %s" % (r["result"], r["passed"], r["failed"], r["errors"], (r.get("candidate_identity") or "-")[:12], "; ".join(out) or "-"))
	END
	)
	printf '%s\t%s\t%s\t%ss\t%s\n' "$name" "$want" "$rc" "$((SECONDS - start))" "$first" | tee -a "$out/results.tsv"
	[[ $rc == "$want" ]]
}

verdict() {
	local out=$1
	if awk -F '\t' '$2 != $3 { bad = 1 } END { exit bad }' "$out/results.tsv"; then
		echo "rerun-reviews: $step: every replay ended as expected ($out/results.tsv)"
	else
		echo "rerun-reviews: $step: FAIL: replays that did not end as expected:"
		awk -F '\t' '$2 != $3' "$out/results.tsv"
		exit 1
	fi
}

case $step in
ref)
	"$bin" record --suite "$suite" --stand "$fx/stand-jvm.yaml" --out "$dir/ref"
	"$bin" noise --suite "$suite" --stand "$fx/stand-jvm.yaml" --ref "$dir/ref" --out "$dir/noise.json"
	"$bin" selfcheck --suite "$suite" --ref "$dir/ref" --noise "$dir/noise.json" > "$dir/selfcheck.txt" || {
		grep -v '^ok' "$dir/selfcheck.txt"
		exit 1
	}
	tail -n 1 "$dir/selfcheck.txt"
	;;
controls)
	out=$dir/controls
	mkdir -p "$out"
	: > "$out/results.tsv"
	ok=0
	replay "$out" jvm-identity "$fx/stand-jvm-identity.yaml" "$dir/ref" 0 || ok=1
	replay "$out" hybrid-catalog "$fx/stand-hybrid-catalog.yaml" "$dir/ref" 0 --repeat=false || ok=1
	replay "$out" hybrid-read "$fx/stand-negative-hybrid-read.yaml" "$dir/ref" 1 --repeat=false || ok=1
	# -1s, before the request (D49). A -250ms shift now falls inside the
	# request-to-sighting window and passes, so it no longer tests the bound.
	replay "$out" clock-early "$fx/stand-negative-clock-early.yaml" "$dir/ref" 1 --repeat=false || ok=1
	echo "jar identity: $(bash "$fx/jar-identity.sh" "$fx/build/libs/ledger.jar")" | tee -a "$out/results.tsv.notes"
	verdict "$out"
	;;
t2)
	out=$dir/t2
	mkdir -p "$out/bin" "$out/defect"
	: > "$out/results.tsv"
	# The reviewer's jars: the stock fixture, and the fixture with its
	# patches (docs/reviews/T2-round3/commands/rebuild-and-replay.txt).
	export STOCK_JAR=$fx/build/libs/ledger.jar JAGO_REVIEW_JAR=$fx/build/libs/ledger.jar
	if [[ ! -f $out/defect/build/libs/ledger.jar ]]; then
		cp -R "$fx/src" "$fx/build.gradle" "$fx/settings.gradle" "$out/defect/"
		for p in "$reviews"/T2-round3/patches/*.patch; do
			f=$(basename "$p")
			f=${f%.patch}
			f=${f%.java}
			patch -s "$out/defect/src/main/java/jago/fixture/ledger/$f.java" < "$p"
		done
		JAVA_HOME=${JAVA_HOME:?} gradle -q -p "$out/defect" bootJar
	fi
	export DEFECT_JAR=$out/defect/build/libs/ledger.jar
	(cd "$reviews/T2" && GOWORK=off go build -o "$out/bin/review-front" ./cmd/front)
	export JAGO_REVIEW_BIN=$out/bin
	subset transfer-ok transfer-ok
	subset funds transfer-insufficient-funds
	s=$reviews/T2-round3/stands
	ok=0
	# Expected: 1 where the review found the defect reported or T17 asks
	# for it to be; 0 where the review named a limit that remains.
	while read -r name stand ref want; do
		[[ $name == \#* ]] && continue
		replay "$out" "$name" "$stand" "$dir/ref-$ref" "$want" || ok=1
	done <<-END
		stock $fx/stand-jvm.yaml transfer-ok 0
		# D49: 100ms and 250ms sit inside the request-to-sighting window
		# and pass (cv 4336, about 264ms; cv 4337). 400ms is before the
		# request and failed all three runs (cv 4337). The -1s control
		# and clock-100ms still guard the bounds.
		clock-early-100ms $s/clock-early-100ms.yaml transfer-ok 0
		clock-early-250ms $s/clock-early-250ms.yaml transfer-ok 0
		clock-early-400ms $s/clock-early-400ms.yaml transfer-ok 1
		clock-100ms $s/clock-100ms.yaml transfer-ok 1
		r1-hidden-column $reviews/T2/stands/stand-hidden-column.yaml transfer-ok 1
		message-before $s/defect-message-before.yaml transfer-ok 1
		message-before-funds $s/defect-message-before.yaml funds 1
		uuid-derived-fresh $s/defect-uuid-derived-fresh.yaml transfer-ok 1
		id-fixed $s/id-fixed.yaml transfer-ok 1
		id-derived $s/id-derived.yaml transfer-ok 1
		header-add $s/defect-header-add.yaml transfer-ok 1
		extra-sql $s/defect-extra-sql.yaml transfer-ok 1
		extra-select1 $s/defect-extra-select1.yaml transfer-ok 0
		header-order $s/defect-header-order.yaml transfer-ok 0
		trunc-MILLIS $s/trunc-MILLIS.yaml transfer-ok 0
		zone-same $s/defect-zone-same.yaml transfer-ok 0
	END
	verdict "$out"
	;;
t6 | t6-jars)
	out=$dir/t6
	mkdir -p "$out/jars" "$out/src"
	names=$(cd "$reviews/T6/stands" && ls *.yaml | sed 's/\.yaml$//')
	# Each variant is its own copy of the fixture, so the builds share
	# nothing but Gradle's caches, which Gradle locks: run them at once.
	# One at a time they took about 15 minutes, each a cold Gradle JVM.
	build_jar() {
		local name=$1 src=$out/src/$1 p
		[[ -f $out/jars/$name.jar ]] && return 0
		rm -rf "$src"
		mkdir -p "$src"
		cp -R "$fx/src" "$fx/build.gradle" "$fx/settings.gradle" "$src/"
		if [[ $name != unmodified-copy ]]; then
			p=$reviews/T6/variants/$name.repaired.patch
			[[ -f $p ]] || p=$reviews/T6/variants/$name.patch
			patch -s -p1 -d "$src" < "$p"
		fi
		JAVA_HOME=${JAVA_HOME:?} gradle -q -p "$src" bootJar
		cp "$src/build/libs/ledger.jar" "$out/jars/$name.jar.part"
		mv "$out/jars/$name.jar.part" "$out/jars/$name.jar"
		echo "rerun-reviews: built $name"
	}
	export -f build_jar
	export out fx reviews
	echo "$names" | tr ' ' '\n' | xargs -P "$build_par" -I{} bash -c 'build_jar "$0"' {}
	[[ $step == t6-jars ]] && exit 0
	: > "$out/results.tsv"
	export JAGO_SEED_JARS=$out/jars
	export -f replay
	export bin suite dir
	# A variant detected in docs/reviews/T6/results.md must still be
	# detected, the four survivors must now be, and the unmodified copy
	# must pass; rollback-separate-tx-transfer must fail, not error.
	for name in $names; do
		want=1
		[[ $name == unmodified-copy ]] && want=0
		echo "$name $want"
	done | xargs -P "$par" -L 1 bash -c 'replay "'"$out"'" "$0" "'"$reviews"'/T6/stands/$0.yaml" "'"$dir"'/ref" "$1" || true'
	sort -o "$out/results.tsv" "$out/results.tsv"
	verdict "$out"
	;;
*)
	echo "usage: rerun-reviews.sh ref|controls|t2|t6 DIR [P]" >&2
	exit 2
	;;
esac
