#!/usr/bin/env bash
set -euo pipefail
export GOWORK=off PYTHONDONTWRITEBYTECODE=1
w=$1 s=$2 old=$3
r="$w/docs/reviews/T4-round12"
python3 "$r/historical.py" "$w" "$s/history" "$old"
python3 "$r/round10.py" "$w" "$s/ten" "$old" "$s/history"
e="$s/history/round11"
python3 "$r/historical_witness.py" "$e" "$w/bin/jago"
"$old" sweep -o "$e/reports/parent-app.json" "$e/jars/app.jar" "$e/jars/lib.jar"
for n in boot-extra-idx boot-extra-noidx boot-sub-idx boot-sub-noidx boot-deep boot-dup boot-ver war-ver; do
  "$old" sweep -o "$e/reports/parent-$n.json" "$e/jars/$n.jar"
done
python3 "$r/rows.py" "$s/history/historical/reports" "$s/ten" "$e/reports" > "$s/history.tsv" 2> "$s/loss.tsv"
