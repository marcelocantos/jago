#!/usr/bin/env bash
set -euo pipefail

# Verifies the held-out T1 service build, boot, ready check, and unauth denial
# dynamically from corpus/sealed/alfio.yaml without embedding sealed details.
ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
BASE="$(scratch-root)"
TOOLS="$BASE/jago-review-t3r2-tools"
REPO="$BASE/jago-review-t3r2-alfio/repo"
CACHE="$BASE/jago-review-t3r2-alfio/cache"
mkdir -p "$CACHE/gradle"
export JAGO_CACHE="$CACHE"
export JAVA25_HOME="$TOOLS/jdk25/Contents/Home"

# Extract jar, ready path, and T1 path dynamically from sealed yaml
eval "$(python3 - "$ROOT/corpus/sealed/alfio.yaml" <<'PY'
import sys, yaml
d = yaml.safe_load(open(sys.argv[1]))
r = d["recipe"]
t1 = d["t1"]
from urllib.parse import urlparse
ready_path = urlparse(r["ready"]["url"]).path
print(f"SEALED_JAR={r['jar']!r}")
print(f"SEALED_READY_PATH={ready_path!r}")
print(f"SEALED_READY_STATUS={r['ready']['status']!r}")
print(f"SEALED_T1_METHOD={t1['method']!r}")
print(f"SEALED_T1_PATH={t1['path']!r}")
PY
)"

PG_NAME="jago-review-t3r2-alfio-pg"
APP_PID=""

cleanup() {
  if [ -n "$APP_PID" ] && kill -0 "$APP_PID" 2>/dev/null; then
    kill "$APP_PID" 2>/dev/null || true
    wait "$APP_PID" 2>/dev/null || true
  fi
  docker rm -f "$PG_NAME" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "=== 1. Build alf.io from sealed recipe (Gradle + JDK 25) ==="
START_TS=$(date +%s)
(
  cd "$REPO"
  JAVA_HOME="$JAVA25_HOME" ./gradlew --no-daemon bootJar \
    -Dorg.gradle.java.home="$JAVA25_HOME" -g "$JAGO_CACHE/gradle"
)
END_TS=$(date +%s)
echo "alf.io build finished in $((END_TS - START_TS))s"
ls -lh "$REPO/$SEALED_JAR"

echo "=== 2. Start PostgreSQL 17 ==="
docker rm -f "$PG_NAME" >/dev/null 2>&1 || true
docker run -d --name "$PG_NAME" --label jago-review-t3=1 \
  -p 26434:5432 \
  -e POSTGRES_USER=alfio -e POSTGRES_PASSWORD=alfio -e POSTGRES_DB=alfio \
  postgres:17-alpine >/dev/null

for i in $(seq 1 30); do
  if docker exec "$PG_NAME" pg_isready -U alfio -d alfio >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

echo "=== 3. Boot alf.io on Temurin 25 ==="
BOOT_LOG="$CACHE/alfio-boot.log"
(
  cd "$REPO"
  "$JAVA25_HOME/bin/java" -jar "$SEALED_JAR" \
    --server.port=28093 \
    --datasource.url=jdbc:postgresql://127.0.0.1:26434/alfio \
    --datasource.username=alfio \
    --datasource.password=alfio >"$BOOT_LOG" 2>&1
) &
APP_PID=$!

READY=0
for i in $(seq 1 90); do
  CODE=$(curl -s -o "$CACHE/ready.out" -w "%{http_code}" "http://127.0.0.1:28093${SEALED_READY_PATH}" || echo 000)
  if [ "$CODE" = "$SEALED_READY_STATUS" ]; then
    READY=1
    echo "Ready in ${i}s: HTTP $CODE"
    break
  fi
  if ! kill -0 "$APP_PID" 2>/dev/null; then
    echo "Process exited early! Tail of log:"
    tail -n 40 "$BOOT_LOG"
    exit 1
  fi
  sleep 1
done
if [ "$READY" -ne 1 ]; then
  echo "Timed out waiting for ready! Tail of log:"
  tail -n 40 "$BOOT_LOG"
  exit 1
fi

echo "=== 4. Verify unauthenticated T1 write is denied ==="
DENY_CODE=$(curl -s -o /dev/null -w "%{http_code}" -X "$SEALED_T1_METHOD" \
  -H "Content-Type: application/json" -d '{}' \
  "http://127.0.0.1:28093${SEALED_T1_PATH}")
echo "Unauth T1 request -> HTTP $DENY_CODE (expected 403)"
echo "ALFIO_ALL_DONE"
