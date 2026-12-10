#!/usr/bin/env bash
set -euo pipefail

BASE="$(scratch-root)"
TOOLS="$BASE/jago-review-t3r2-tools"
REPO="$BASE/jago-review-t3r2-reitti/repo"
CACHE="$BASE/jago-review-t3r2-reitti/cache"
mkdir -p "$CACHE/m2"
# Supply Maven 3.9.11 at $JAGO_CACHE/maven as required by the recipe comment
if [ ! -x "$CACHE/maven/bin/mvn" ]; then
  cp -R "$TOOLS/maven" "$CACHE/maven"
fi
export JAGO_CACHE="$CACHE"
JAVA25="$TOOLS/jdk25/Contents/Home/bin/java"

PG_NAME="jago-review-t3r2-reitti-pg"
REDIS_NAME="jago-review-t3r2-reitti-redis"
APP_PID=""

cleanup() {
  if [ -n "$APP_PID" ] && kill -0 "$APP_PID" 2>/dev/null; then
    kill "$APP_PID" 2>/dev/null || true
    wait "$APP_PID" 2>/dev/null || true
  fi
  docker rm -f "$PG_NAME" "$REDIS_NAME" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "=== 1. Build reitti at pinned rev ==="
START_TS=$(date +%s)
(
  cd "$REPO"
  docker run --rm --label jago-review-t3=1 \
    -v "$PWD":/src -v "$JAGO_CACHE/m2":/root/.m2 -v "$JAGO_CACHE/maven":/opt/maven -w /src \
    eclipse-temurin:25-jdk \
    /opt/maven/bin/mvn -B -DskipTests package -Dmaven.repo.local=/root/.m2
)
END_TS=$(date +%s)
echo "Build finished in $((END_TS - START_TS))s"
ls -lh "$REPO/target/reitti-app.jar"

echo "=== 2. Start PostGIS and Redis ==="
docker rm -f "$PG_NAME" "$REDIS_NAME" >/dev/null 2>&1 || true
docker run -d --name "$PG_NAME" --label jago-review-t3=1 \
  -p 26432:5432 \
  -e POSTGRES_USER=reitti -e POSTGRES_PASSWORD=reitti -e POSTGRES_DB=reittidb \
  imresamu/postgis:17-3.5-alpine >/dev/null
docker run -d --name "$REDIS_NAME" --label jago-review-t3=1 \
  -p 26479:6379 \
  redis:7-alpine >/dev/null

for i in $(seq 1 60); do
  if docker exec "$PG_NAME" psql -h 127.0.0.1 -U reitti -d reittidb -c "SELECT 1" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
docker exec "$PG_NAME" psql -h 127.0.0.1 -U reitti -d reittidb -c "CREATE EXTENSION IF NOT EXISTS postgis; CREATE EXTENSION IF NOT EXISTS btree_gist;"

echo "=== 3. Boot reitti on Temurin 25 ==="
BOOT_LOG="$CACHE/reitti-boot.log"
(
  cd "$REPO"
  "$JAVA25" -jar target/reitti-app.jar \
    --server.port=28091 \
    --spring.datasource.url=jdbc:postgresql://127.0.0.1:26432/reittidb \
    --spring.datasource.username=reitti \
    --spring.datasource.password=reitti \
    --spring.data.redis.host=127.0.0.1 \
    --spring.data.redis.port=26479 >"$BOOT_LOG" 2>&1
) &
APP_PID=$!

READY=0
for i in $(seq 1 60); do
  CODE=$(curl -s -o "$CACHE/health.json" -w "%{http_code}" http://127.0.0.1:28091/actuator/health || echo 000)
  if [ "$CODE" = "200" ]; then
    READY=1
    echo "Ready in ${i}s: HTTP $CODE $(cat "$CACHE/health.json")"
    break
  fi
  if ! kill -0 "$APP_PID" 2>/dev/null; then
    echo "Process exited early! Tail of log:"
    tail -n 50 "$BOOT_LOG"
    exit 1
  fi
  sleep 1
done
if [ "$READY" -ne 1 ]; then
  echo "Timed out waiting for health! Tail of log:"
  tail -n 50 "$BOOT_LOG"
  exit 1
fi

echo "=== 4. Execute T10 pilot operations from corpus/pilot-operations.md ==="
CJ="$CACHE/cookies.txt"
rm -f "$CJ"

# Check /setup before setup
SETUP_GET=$(curl -s -c "$CJ" -b "$CJ" -D "$CACHE/setup_hdr.txt" -o "$CACHE/setup.html" -w "%{http_code}" http://127.0.0.1:28091/setup)
echo "GET /setup -> HTTP $SETUP_GET"
CSRF_SETUP=$(awk '$6=="XSRF-TOKEN"{print $7}' "$CJ" | tail -n 1)
if [ -z "$CSRF_SETUP" ]; then
  CSRF_SETUP=$(python3 -c 'import re,sys; m=re.search(r"name=\"_csrf\"[^>]*value=\"([^\"]+)\"", open(sys.argv[1]).read()); print(m.group(1) if m else "")' "$CACHE/setup.html")
fi
echo "Setup CSRF len: ${#CSRF_SETUP}"

# Complete setup (set admin password)
SETUP_POST=$(curl -s -c "$CJ" -b "$CJ" -o "$CACHE/setup_post.html" -w "%{http_code}" \
  -X POST http://127.0.0.1:28091/setup \
  -H "X-XSRF-TOKEN: $CSRF_SETUP" \
  --data-urlencode "_csrf=$CSRF_SETUP" \
  --data-urlencode "username=admin" \
  --data-urlencode "displayName=Admin" \
  --data-urlencode "password=ReviewAdmin123!")
echo "POST /setup -> HTTP $SETUP_POST"

# Op 3: Denied — GET /api/v1/visits with no cookie and no auth header after setup
DENIED_CODE=$(curl -s -o "$CACHE/denied.out" -w "%{http_code}" http://127.0.0.1:28091/api/v1/visits)
echo "Op 3 (Denied) GET /api/v1/visits (unauth) -> HTTP $DENIED_CODE body=$(cat "$CACHE/denied.out")"

# Login as admin
rm -f "$CJ"
curl -s -c "$CJ" -b "$CJ" -o "$CACHE/login.html" http://127.0.0.1:28091/login >/dev/null
CSRF_LOGIN=$(awk '$6=="XSRF-TOKEN"{print $7}' "$CJ" | tail -n 1)
if [ -z "$CSRF_LOGIN" ]; then
  CSRF_LOGIN=$(python3 -c 'import re,sys; m=re.search(r"name=\"_csrf\"[^>]*value=\"([^\"]+)\"", open(sys.argv[1]).read()); print(m.group(1) if m else "")' "$CACHE/login.html")
fi
LOGIN_CODE=$(curl -s -c "$CJ" -b "$CJ" -o /dev/null -w "%{http_code}" \
  -X POST http://127.0.0.1:28091/login \
  -H "X-XSRF-TOKEN: $CSRF_LOGIN" \
  --data-urlencode "_csrf=$CSRF_LOGIN" \
  --data-urlencode "username=admin" \
  --data-urlencode "password=ReviewAdmin123!")
echo "POST /login -> HTTP $LOGIN_CODE"

# Fetch fresh CSRF token from /settings/job-status as described in pilot-operations.md
JOB_CODE=$(curl -s -c "$CJ" -b "$CJ" -o "$CACHE/job.html" -w "%{http_code}" http://127.0.0.1:28091/settings/job-status)
echo "GET /settings/job-status -> HTTP $JOB_CODE"
CSRF_AUTH=$(awk '$6=="XSRF-TOKEN"{print $7}' "$CJ" | tail -n 1)
echo "Auth CSRF len: ${#CSRF_AUTH}"

# Op 1: JDBC write — POST /settings/users
OP1_CODE=$(curl -s -c "$CJ" -b "$CJ" -o "$CACHE/op1.html" -w "%{http_code}" \
  -X POST http://127.0.0.1:28091/settings/users \
  -H "X-XSRF-TOKEN: $CSRF_AUTH" \
  --data-urlencode "_csrf=$CSRF_AUTH" \
  --data-urlencode "username=pilotuser" \
  --data-urlencode "displayName=Pilot User" \
  --data-urlencode "password=PilotUser123!" \
  --data-urlencode "role=USER" \
  --data-urlencode "preferred_language=EN" \
  --data-urlencode "unit_system=METRIC" \
  --data-urlencode "time_display_mode=DEFAULT" \
  --data-urlencode "time_mode=TWENTY_FOUR_HOUR" \
  --data-urlencode "day_start_time=00:00" \
  --data-urlencode "color=#4a90e2" \
  --data-urlencode "userType=NORMAL")
echo "Op 1 POST /settings/users -> HTTP $OP1_CODE"
grep -o "User created successfully" "$CACHE/op1.html" || echo "WARN: expected fragment not found; snippet: $(head -c 300 "$CACHE/op1.html")"
docker exec "$PG_NAME" psql -U reitti -d reittidb -c "SELECT id, username, role FROM users ORDER BY id;"
NEW_UID=$(docker exec "$PG_NAME" psql -U reitti -d reittidb -tAc "SELECT id FROM users WHERE username='pilotuser';")
echo "Created user id: $NEW_UID"
echo "user_settings rows for $NEW_UID before Op 2:"
docker exec "$PG_NAME" psql -U reitti -d reittidb -tAc "SELECT count(*) FROM user_settings WHERE user_id=$NEW_UID;"

# Op 2: Rollback — insert blocking location_metadata row, then POST /settings/users/{id}/delete
docker exec "$PG_NAME" psql -U reitti -d reittidb -c \
  "INSERT INTO location_metadata (user_id, context_type, time_range, metadata) VALUES ($NEW_UID, 'VISIT', tstzrange('2026-01-01T00:00:00Z', '2026-01-01T01:00:00Z'), '{}'::jsonb);"
CSRF_AUTH2=$(awk '$6=="XSRF-TOKEN"{print $7}' "$CJ" | tail -n 1)
OP2_CODE=$(curl -s -c "$CJ" -b "$CJ" -o "$CACHE/op2.html" -w "%{http_code}" \
  -X POST "http://127.0.0.1:28091/settings/users/${NEW_UID}/delete" \
  -H "X-XSRF-TOKEN: $CSRF_AUTH2" \
  --data-urlencode "_csrf=$CSRF_AUTH2")
echo "Op 2 POST /settings/users/${NEW_UID}/delete -> HTTP $OP2_CODE"
grep -o "location_metadata_user_id_fkey" "$CACHE/op2.html" || echo "WARN: FK error text not found; snippet: $(head -c 400 "$CACHE/op2.html")"
echo "Post-Op2 counts (all must be 1):"
docker exec "$PG_NAME" psql -U reitti -d reittidb -tAc \
  "SELECT 'users=' || (SELECT count(*) FROM users WHERE id=$NEW_UID) || ', user_settings=' || (SELECT count(*) FROM user_settings WHERE user_id=$NEW_UID) || ', location_metadata=' || (SELECT count(*) FROM location_metadata WHERE user_id=$NEW_UID);"

echo "=== 5. Build oldest replay commit bf099665231abd1806100309ef46cf501b476fb0 ==="
OLD_DIR="$BASE/jago-review-t3r2-reitti/oldest"
rm -rf "$OLD_DIR"
git clone -q "$REPO" "$OLD_DIR"
git -C "$OLD_DIR" checkout -q bf099665231abd1806100309ef46cf501b476fb0
(
  cd "$OLD_DIR"
  docker run --rm --label jago-review-t3=1 \
    -v "$PWD":/src -v "$JAGO_CACHE/m2":/root/.m2 -v "$JAGO_CACHE/maven":/opt/maven -w /src \
    eclipse-temurin:25-jdk \
    /opt/maven/bin/mvn -B -DskipTests package -Dmaven.repo.local=/root/.m2
)
ls -lh "$OLD_DIR/target/reitti-app.jar"
echo "REITTI_ALL_DONE"
