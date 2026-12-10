#!/bin/bash
# usage: step1.sh LINE
. /Volumes/Storage/worktrees/jago-jdbc-check/env.sh
LINE=$1
cd $S/stock
export JAGO_JDBC_BOOT_LINE=$LINE
start=$(date +%s)
go test -json -count=1 ./rt/jdbc/... ./rt/tx/... > $S/out/step1-$LINE.json 2> $S/out/step1-$LINE.stderr
rc=$?
echo "exit=$rc wall=$(( $(date +%s)-start ))s" > $S/out/step1-$LINE.status
