#!/bin/bash
# Census of what a small Spring Boot app (spring-petclinic) needs at run time:
# AOT-generated sources, loaded classes by origin, run-time-generated classes.
set -euo pipefail
work="$1"
export JAVA_HOME=/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home
export PATH="$JAVA_HOME/bin:$PATH"
mkdir -p "$work"
cd "$work"
[ -d spring-petclinic ] || git clone --depth 1 https://github.com/spring-projects/spring-petclinic.git
cd spring-petclinic
git log -1 --format='petclinic %H %ad'
./mvnw -q -B -Dmaven.repo.local="$work/m2" -DskipTests -Dcheckstyle.skip -Dspring-javaformat.skip -Pnative package
jar=$(ls target/*.jar | grep -v original | head -1)
echo "jar: $jar $(stat -f %z "$jar") bytes"

run() { # name, extra jvm args
  name="$1"; shift
  log="$work/classload-$name.log"
  java -Xshare:off "-Xlog:class+load=info:file=$log" "$@" -jar "$jar" --server.port=18099 >"$work/app-$name.log" 2>&1 &
  pid=$!
  for _ in $(seq 1 120); do
    curl -sf -o /dev/null http://127.0.0.1:18099/ && break
    sleep 1
  done
  for path in / /owners/find '/owners?lastName=' /owners/1 /owners/1/edit /vets.html /vets /oups /actuator/health; do
    printf '%s %s\n' "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:18099$path")" "$path"
  done
  ps -o rss= -p "$pid" | awk '{printf "rss_mb %d\n", $1/1024}'
  kill "$pid"; wait "$pid" 2>/dev/null || true
  grep -E 'Started PetClinicApplication' "$work/app-$name.log" || true
}

echo "== run: reflective (default)"; run plain
echo "== run: AOT"; run aot -Dspring.aot.enabled=true
