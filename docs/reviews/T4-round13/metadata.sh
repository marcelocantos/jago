#!/usr/bin/env bash
set -euo pipefail
w=$1 work=$2 rest=$3
r="$w/docs/reviews/T4-round12"
j="$(/usr/libexec/java_home -v 21)/bin"
src="$(dirname "$(dirname "$rest")")"
cd "$work/rest"
mkdir -p meta-reader
"$j/javac" -d meta-reader "$r/AnnotationSites.java"
"$j/java" -cp 'meta-reader:BOOT-INF/classes:BOOT-INF/lib/*' review.AnnotationSites "$src/src/main/java" "$src/target/generated-sources/openapi/src/main/java" "$src/target/generated-sources/annotations" > annotation-sites.tsv
"$j/javac" -proc:none -d meta-reader -cp 'BOOT-INF/lib/*' "$r/StoredValues.java"
"$j/java" -cp 'meta-reader:BOOT-INF/lib/*' review.StoredValues BOOT-INF/classes > stored.tsv
python3 "$r/metadata.py" "$PWD" "$w" > metadata.tsv
cut -f1-6 metadata.tsv > measured.tsv
cut -f1-6 "$r/metadata-sites.tsv" > expected.tsv
cmp expected.tsv measured.tsv
