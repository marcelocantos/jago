#!/bin/bash
# usage: step23.sh LINE
. /Volumes/Storage/worktrees/jago-jdbc-check/env.sh
LINE=$1
cd $S/matrix
export JAGO_JDBC_BOOT_LINE=$LINE
st=$(date +%s)
JAGO_JDBC_ONLY=matrix-audit- go test -json -count=1 ./rt/jdbc -run '^TestFixtures$' > $S/out/step2-matrix-$LINE.json 2> $S/out/step2-matrix-$LINE.stderr
echo "step2 exit=$? wall=$(( $(date +%s)-st ))s" > $S/out/step2-matrix-$LINE.status
st=$(date +%s)
go test -json -count=1 -tags jagoreview ./docs/reviews/rt-jdbc-round3 -run 'TestRoundThree|TestJpaOpenInViewBoundary' > $S/out/step3-round3-$LINE.json 2> $S/out/step3-round3-$LINE.stderr
echo "step3 exit=$? wall=$(( $(date +%s)-st ))s" > $S/out/step3-round3-$LINE.status
