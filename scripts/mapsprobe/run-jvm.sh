#!/bin/bash
# usage: run-jvm.sh SCRIPT   -- the probe script on the JVM (stdout)
here=$(cd "$(dirname "$0")" && pwd)
jh=${JAVA_HOME:-$(/usr/libexec/java_home -v 21)}
exec "$jh/bin/java" --add-opens java.base/java.util=ALL-UNNAMED --add-opens java.base/java.util.concurrent=ALL-UNNAMED "$here/P.java" < "$1"
