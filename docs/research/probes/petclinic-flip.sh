#!/bin/bash
# Counterfactual boots: does changing one config key change the set of
# classes PetClinic loads or generates? Two identical runs give the noise.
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

run() { # name, extra app args
  name="$1"; shift
  java -Xshare:off "-Xlog:class+load=info:file=$work/load-$name.log" -jar "$jar" --server.port=18099 "$@" >"$work/app-$name.log" 2>&1 &
  pid=$!
  for _ in $(seq 1 120); do curl -sf -o /dev/null http://127.0.0.1:18099/ && break; sleep 1; done
  for path in / /owners/find '/owners?lastName=' /owners/1 /owners/1/edit /vets.html /vets /oups /actuator/health; do
    curl -s -o /dev/null "http://127.0.0.1:18099$path"
  done
  kill "$pid"; wait "$pid" 2>/dev/null || true
  echo "ran $name"
}

run base1
run base2
run base3
run openinview --spring.jpa.open-in-view=false
run vthreads --spring.threads.virtual.enabled=true
run mgmtport --management.server.port=18098
run values --server.tomcat.threads.max=50 --spring.datasource.hikari.maximum-pool-size=3 --spring.datasource.hikari.connection-timeout=5000 --server.servlet.session.timeout=10m
run loglevel --logging.level.root=WARN
run cachetype --spring.cache.type=simple
