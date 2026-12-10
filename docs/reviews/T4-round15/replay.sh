#!/usr/bin/env bash
set -euo pipefail
export GOWORK=off PYTHONDONTWRITEBYTECODE=1 GOMAXPROCS=3 JAVA_TOOL_OPTIONS=-XX:ActiveProcessorCount=3
export PATH="$HOME/.py/bin:$PATH"
root=$(scratch-root)
w="$root/jago-review-t4r15" s="$root/jago-review-t4r15-data" old="$root/jago-review-t4r15-old/bin/jago"
c="$root/jago-census" r="$w/docs/reviews/T4-round13" p="$w/docs/reviews/T4-round14"
d=$(cd "$(dirname "$0")" && pwd)
pet="$root/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar"
rest="$c/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"
j="$(/usr/libexec/java_home -v 21)/bin"
case "$1" in
baseline) bash "$r/baseline.sh" "$w" "$s" "$pet" "$rest" "$old" ;;
history) bash "$r/history.sh" "$w" "$s" "$old" ;;
prior)
 for n in mall lite eladmin; do
   case "$n" in
   mall) jar="$c/mall-admin/src/mall-admin/target/mall-admin-1.0-SNAPSHOT.jar" ;;
   lite) jar="$c/litemall/src/litemall-all/target/litemall-all-0.1.0-exec.jar" ;;
   eladmin) jar="$c/eladmin/src/eladmin/eladmin-system/target/eladmin-system-2.9.jar" ;;
   esac
   mkdir -p "$s/$n"
   "$old" sweep -o "$s/$n/old.json" "$jar"
   "$w/bin/jago" sweep -o "$s/$n/new.json" "$jar"
 done ;;
scans)
 python3 "$r/scans.py" "$s" "$rest" "$w/bin/jago"
 python3 "$p/properties.py" "$r/scans.py" "$s" "$rest" "$w/bin/jago"
 for f in "$s"/scan-*/app.jar; do "$old" sweep -o "$(dirname "$f")/old.json" "$f"; done
 bash "$r/positions.sh" "$s" "$w/bin/jago"
 bash "$r/hierarchy.sh" "$s" "$w/bin/jago"
 spec="$s/pet/BOOT-INF/lib/jspecify-1.0.1.jar"
 "$old" sweep -o "$s/modular/old.json" "$s/modular.jar" "$spec"
 "$old" sweep -o "$s/pos/old.json" "$s/pos.jar" "$spec" "$s"/seed-libs/*.jar
 "$old" sweep -o "$s/hierarchy/old.json" "$s/hierarchy.jar" "$s"/seed-libs/*.jar ;;
portal|shenyu)
 n=$1
 case "$n" in
 portal) jar="$c/mall-portal/src/mall-portal/target/mall-portal-1.0-SNAPSHOT.jar"; prefix=mall- ;;
 shenyu) jar="$c/shenyu/src/shenyu-admin/target/shenyu-admin.jar"; prefix=shenyu- ;;
 esac
 python3 "$r/prepare.py" "$s/$n" "$w" "$jar" "$old" "$prefix"
 python3 "$r/instructions.py" "$w" "$s/$n" "$s/$n/new.json" > "$s/$n/bytecode.log"
 ;;
esac
