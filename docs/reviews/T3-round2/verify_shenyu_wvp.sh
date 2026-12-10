#!/usr/bin/env bash
set -euo pipefail

BASE="$(scratch-root)"
TOOLS="$BASE/jago-review-t3r2-tools"
export PATH="$TOOLS/maven/bin:$PATH"
export JAVA_HOME="$(/usr/libexec/java_home -v 21)"

SHENYU_REPO="$BASE/jago-review-t3r2-shenyu/repo"
SHENYU_CACHE="$BASE/jago-review-t3r2-shenyu/cache"
WVP_REPO="$BASE/jago-review-t3r2-wvp/repo"
WVP_CACHE="$BASE/jago-review-t3r2-wvp/cache"
mkdir -p "$SHENYU_CACHE/m2" "$WVP_CACHE/m2"

REDIS_NAME="jago-review-t3r2-wvp-redis"
SHENYU_PID=""
WVP_PID=""

cleanup() {
  for p in "$SHENYU_PID" "$WVP_PID"; do
    if [ -n "$p" ] && kill -0 "$p" 2>/dev/null; then
      kill "$p" 2>/dev/null || true
      wait "$p" 2>/dev/null || true
    fi
  done
  docker rm -f "$REDIS_NAME" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "=== 1. Build & boot shenyu (with Maven 3.9.11 added to PATH) ==="
T0=$(date +%s)
(
  cd "$SHENYU_REPO"
  export JAGO_CACHE="$SHENYU_CACHE"
  mvn -B -DskipTests -Dmaven.javadoc.skip=true -Dcheckstyle.skip=true -Dspotless.check.skip=true \
    -pl shenyu-admin -am install -Dmaven.repo.local="$JAGO_CACHE/m2"
  mvn -B -DskipTests -Dmaven.javadoc.skip=true -Dcheckstyle.skip=true -Dspotless.check.skip=true \
    -pl shenyu-admin package spring-boot:repackage -Dmaven.repo.local="$JAGO_CACHE/m2"
)
T1=$(date +%s)
echo "shenyu build finished in $((T1 - T0))s"
ls -lh "$SHENYU_REPO/shenyu-admin/target/shenyu-admin.jar"

(
  cd "$SHENYU_REPO"
  "$JAVA_HOME/bin/java" -jar shenyu-admin/target/shenyu-admin.jar \
    --server.port=28097 \
    --shenyu.jwt.secretKey=review-t3r2-key-0123456789abcdef >"$SHENYU_CACHE/boot.log" 2>&1
) &
SHENYU_PID=$!

S_READY=0
for i in $(seq 1 60); do
  CODE=$(curl -s -o "$SHENYU_CACHE/health.json" -w "%{http_code}" http://127.0.0.1:28097/actuator/health || echo 000)
  if [ "$CODE" = "200" ]; then
    S_READY=1
    echo "shenyu ready in ${i}s: HTTP $CODE $(cat "$SHENYU_CACHE/health.json")"
    break
  fi
  if ! kill -0 "$SHENYU_PID" 2>/dev/null; then
    echo "shenyu exited early!"
    tail -n 40 "$SHENYU_CACHE/boot.log"
    exit 1
  fi
  sleep 1
done
kill "$SHENYU_PID" 2>/dev/null || true
wait "$SHENYU_PID" 2>/dev/null || true
SHENYU_PID=""
[ "$S_READY" -eq 1 ]

echo ""
echo "=== 2. Build & boot wvp-gb28181-pro (with Maven 3.9.11 added to PATH) ==="
T2=$(date +%s)
(
  cd "$WVP_REPO"
  export JAGO_CACHE="$WVP_CACHE"
  mvn -B -DskipTests package -Dmaven.repo.local="$JAGO_CACHE/m2"
)
T3=$(date +%s)
echo "wvp-gb28181-pro build finished in $((T3 - T2))s"
if [ -f "$WVP_REPO/target/wvp-pro-3.0.0-TIMESTAMP.jar" ]; then
  echo "literal jar target/wvp-pro-3.0.0-TIMESTAMP.jar EXISTS"
else
  echo "literal jar target/wvp-pro-3.0.0-TIMESTAMP.jar DOES NOT EXIST (actual files below):"
  ls -lh "$WVP_REPO"/target/wvp-pro-3.0.0-*.jar
fi

docker rm -f "$REDIS_NAME" >/dev/null 2>&1 || true
docker run -d --name "$REDIS_NAME" --label jago-review-t3=1 \
  -p 26437:6379 redis:7-alpine >/dev/null
sleep 2

(
  cd "$WVP_REPO"
  "$JAVA_HOME/bin/java" -jar target/wvp-pro-3.0.0-*.jar \
    --spring.config.additional-location=file:src/main/resources/ \
    --server.port=28096 \
    --ftp.enable=false \
    --jt1078.enable=false \
    --spring.data.redis.host=127.0.0.1 \
    --spring.data.redis.port=26437 \
    --spring.data.redis.database=2 >"$WVP_CACHE/boot.log" 2>&1
) &
WVP_PID=$!

W_READY=0
for i in $(seq 1 60); do
  CODE=$(curl -s -o "$WVP_CACHE/login.json" -w "%{http_code}" -X POST \
    -H "Content-Type: application/json" -d '{}' \
    http://127.0.0.1:28096/api/user/login || echo 000)
  if [ "$CODE" = "400" ]; then
    W_READY=1
    echo "wvp-gb28181-pro ready in ${i}s: HTTP $CODE $(cat "$WVP_CACHE/login.json")"
    break
  fi
  if ! kill -0 "$WVP_PID" 2>/dev/null; then
    echo "wvp exited early!"
    tail -n 40 "$WVP_CACHE/boot.log"
    exit 1
  fi
  sleep 1
done
[ "$W_READY" -eq 1 ]
echo "SHENYU_WVP_ALL_DONE"
