#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
build=$1 work=$2 pet=$3 rest=$4 old=$5
export GOWORK=off PYTHONDONTWRITEBYTECODE=1
r="$build/docs/reviews/T4-round12"
b="$build/bin/jago"
j="$(/usr/libexec/java_home -v 21)/bin"
mkdir "$work/pet" "$work/rest"
(cd "$work/pet" && unzip -q "$pet" 'BOOT-INF/*' && "$b" sweep -o pet.json "$pet" && "$j/jdeps" --multi-release 21 -verbose:class -filter:none --ignore-missing-deps --class-path 'BOOT-INF/lib/*' BOOT-INF/classes > jdeps.txt)
"$old" sweep -o "$work/pet/old.json" "$pet"
cd "$work/rest"
"$b" sweep -o pet2.json "$pet"
cmp pet2.json "$work/pet/pet.json"
unzip -q "$rest" 'BOOT-INF/*'
"$b" sweep -o rest.json "$rest"
"$old" sweep -o old.json "$rest"
python3 "$r/startup.py" "$PWD" "$rest"
bash "$here/metadata.sh" "$build" "$work" "$rest"
mkdir "$work/fixtures"
ln -s "$work/rest/BOOT-INF" "$work/fixtures/BOOT-INF"
cd "$work/fixtures"
python3 "$r/scan.py" "$PWD" "$b" "$rest"
python3 "$r/textlabels.py" "$PWD" "$b"
"$j/javac" -g -d compiled-scan -cp 'BOOT-INF/lib/*' "$r/TypeUse.java"
"$j/jar" cf typeuse.jar -C compiled-scan recipe/TypeUse.class
"$j/java" -cp 'typeuse.jar:BOOT-INF/lib/*' recipe.TypeUse
"$b" sweep -o typeuse.json typeuse.jar BOOT-INF/lib/jspecify-*.jar
python3 "$r/boot_witness.py" "$PWD" "$b" "$rest"
bash "$here/fixture-compare.sh" "$work" "$old"
