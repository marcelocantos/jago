#!/bin/bash
# How many documented config keys does PetClinic's classpath carry, and how
# many of them do property conditions consult?
set -euo pipefail
work="$1"
export JAVA_HOME=/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home
export PATH="$JAVA_HOME/bin:$PATH"
mkdir -p "$work"
cd "$work"
[ -d spring-petclinic ] || git clone -q --depth 1 https://github.com/spring-projects/spring-petclinic.git
cd spring-petclinic
./mvnw -q -B -Dmaven.repo.local="$work/m2" -DskipTests -Dcheckstyle.skip -Dspring-javaformat.skip package
jar=$(ls "$PWD"/target/*.jar | grep -v original | head -1)
mkdir -p "$work/x" && cd "$work/x" && unzip -q -o "$jar"
java -jar "$jar" --server.port=18099 --management.endpoints.web.exposure.include='*' >"$work/app.log" 2>&1 &
pid=$!
for _ in $(seq 1 120); do curl -sf -o /dev/null http://127.0.0.1:18099/ && break; sleep 1; done
curl -s http://127.0.0.1:18099/actuator/conditions >"$work/conditions.json"
curl -s http://127.0.0.1:18099/actuator/env >"$work/env.json"
kill "$pid"; wait "$pid" 2>/dev/null || true
echo done
