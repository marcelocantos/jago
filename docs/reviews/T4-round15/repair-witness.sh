#!/usr/bin/env bash
set -euo pipefail
root=$(scratch-root)
s="$root/jago-review-t4r15-data" c="$root/jago-census" w="$root/jago-review-t4r15"
r="$w/docs/reviews/T4-round13" base="$w/docs/reviews/T4-round14" j="$(/usr/libexec/java_home -v 21)/bin"
export JAVA_TOOL_OPTIONS=-XX:ActiveProcessorCount=3 PYTHONDONTWRITEBYTECODE=1
mkdir -p "$s/repair-sidecar"
cp "$base/"{JpaWitness.java,WebSocketWitness.java,listener.py} "$s/repair-sidecar"
sed -e 's/jago-review-t4r14-/jago-review-t4r15-/g' -e 's/-verbose:class /-Dserver.address=127.0.0.1 /' "$base/boot.sh" > "$s/repair-sidecar/boot.sh"
cd "$s/scantrace"
"$j/javac" -proc:none --release 8 -cp asm.jar -d classes "$base/LibraryTrace.java"
printf 'Premain-Class: review.LibraryTrace\nClass-Path: asm.jar\n' > library-manifest
"$j/jar" cfm library.jar library-manifest -C classes .
docker exec jago-review-t4r15-mysql mysql -e 'CREATE DATABASE eladmin'
docker exec -i jago-review-t4r15-mysql mysql eladmin < "$c/eladmin/src/sql/eladmin.sql"
for n in eladmin mall; do
 case "$n" in
 eladmin) jar="$c/eladmin/src/eladmin/eladmin-system/target/eladmin-system-2.9.jar" ;;
 mall) jar="$c/mall-admin/src/mall-admin/target/mall-admin-1.0-SNAPSHOT.jar" ;;
 esac
 (cd "$s/$n" && unzip -q "$jar" 'BOOT-INF/*')
 bash "$s/repair-sidecar/boot.sh" "$s" "$c" "$r" "$n"
done
