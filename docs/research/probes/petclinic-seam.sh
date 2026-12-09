#!/bin/bash
# Size the Spring-aware seam for spring-petclinic: beans in the live context,
# handler mappings, and the framework types the app's own classes reference.
set -euo pipefail
work="$1"
export JAVA_HOME=/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home
export PATH="$JAVA_HOME/bin:$PATH"
mkdir -p "$work"
cd "$work"
[ -d spring-petclinic ] || git clone -q --depth 1 https://github.com/spring-projects/spring-petclinic.git
cd spring-petclinic
./mvnw -q -B -Dmaven.repo.local="$work/m2" -DskipTests -Dcheckstyle.skip -Dspring-javaformat.skip package
jar=$(ls target/*.jar | grep -v original | head -1)
java -jar "$jar" --server.port=18099 --management.endpoints.web.exposure.include='*' >"$work/app.log" 2>&1 &
pid=$!
for _ in $(seq 1 120); do curl -sf -o /dev/null http://127.0.0.1:18099/ && break; sleep 1; done
for ep in beans mappings conditions configprops; do
  curl -s "http://127.0.0.1:18099/actuator/$ep" >"$work/$ep.json"
  echo "$ep $(stat -f %z "$work/$ep.json") bytes"
done
kill "$pid"; wait "$pid" 2>/dev/null || true
# Class-level dependencies of the application's own compiled classes.
jdeps -verbose:class -cp 'target/classes' --ignore-missing-deps target/classes >"$work/jdeps.txt" 2>/dev/null || true
wc -l "$work/jdeps.txt"
