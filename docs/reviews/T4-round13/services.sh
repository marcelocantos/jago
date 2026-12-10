#!/usr/bin/env bash
set -euo pipefail
build=$1 work=$2 census=$3 old=$4 service=$5
here=$(cd "$(dirname "$0")" && pwd)
case "$service" in
  mall) jar="$census/mall-admin/src/mall-admin/target/mall-admin-1.0-SNAPSHOT.jar"; prefix=mall- ;;
  lite) jar="$census/litemall/src/litemall-all/target/litemall-all-0.1.0-exec.jar"; prefix=litemall- ;;
esac
python3 "$here/prepare.py" "$work/$service" "$build" "$jar" "$old" "$prefix"
python3 "$here/instructions.py" "$build" "$work/$service" "$work/$service/new.json" > "$work/$service/bytecode.log"
