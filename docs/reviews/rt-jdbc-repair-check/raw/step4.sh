#!/bin/bash
# usage: step4.sh LINE HOSTPORT
. /Volumes/Storage/worktrees/jago-jdbc-check/env.sh
LINE=$1; HP=$2
export JAGO_JDBC_BOOT_LINE=$LINE
cd $S/matrix/docs/reviews/rt-jdbc-round3
CP="$S/cfg/classes-$LINE:$(cat $S/cfg/cp-$LINE.txt)"
st=$(date +%s)
python3 config_trials.py $HP "$CP" $S/cfg/config-probe > $S/out/step4-config-$LINE.tsv 2> $S/out/step4-config-$LINE.stderr
echo "step4 exit=$? wall=$(( $(date +%s)-st ))s" > $S/out/step4-config-$LINE.status
