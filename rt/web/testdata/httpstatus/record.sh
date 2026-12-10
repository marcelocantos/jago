#!/bin/sh
# Writes boot-<line>.json: HttpStatus as the Spring of one recorder build
# defines it. Usage: record.sh <recorder lib dir> <line>   (for example
# .../install/recorder/lib 3.5). The recorder is built as rt/web/README.md
# describes; the JDK is 21.
set -eu
lib=$1
line=$2
here=$(cd "$(dirname "$0")" && pwd)
java -cp "$lib/*" "$here/HttpStatusTable.java" > "$here/boot-$line.json"
