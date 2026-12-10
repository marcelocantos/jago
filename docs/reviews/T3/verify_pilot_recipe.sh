#!/usr/bin/env bash
set -euo pipefail

export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
SCRATCH="$(scratch-root)"
WORKDIR="$SCRATCH/jago-review-t3-work/spring-petclinic-rest"
export JAGO_CACHE="$SCRATCH/jago-review-t3-cache-pilot"
mkdir -p "$JAGO_CACHE"

PG_NAME="jago-review-t3-pilot-pg"
APP_PID=""
cleanup() {
  if [ -n "$APP_PID" ] && kill -0 "$APP_PID" 2>/dev/null; then
    kill "$APP_PID" 2>/dev/null || true
    wait "$APP_PID" 2>/dev/null || true
  fi
  docker rm -f "$PG_NAME" >/dev/null 2>&1 || true
}
trap cleanup EXIT

cd "$WORKDIR"
echo "=== [pilot] BUILD ==="
test -n "$JAGO_CACHE"
chmod +x mvnw
./mvnw -B -DskipTests package -Dmaven.repo.local="$JAGO_CACHE/m2"
ls -la target/spring-petclinic-rest-4.0.2.jar

echo "=== [pilot] START POSTGRES ==="
docker rm -f "$PG_NAME" >/dev/null 2>&1 || true
docker run -d --rm --name "$PG_NAME" --label jago-review-t3=1 \
  -p 15433:5432 \
  -e POSTGRES_USER=petclinic \
  -e POSTGRES_PASSWORD=petclinic \
  -e POSTGRES_DB=petclinic \
  postgres:18.3 -c log_statement=all

for i in $(seq 1 30); do
  if docker exec "$PG_NAME" pg_isready -U petclinic -d petclinic >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

echo "=== [pilot] BOOT ==="
APP_LOG="$JAGO_CACHE/boot.log"
POSTGRES_URL=jdbc:postgresql://127.0.0.1:15433/petclinic \
POSTGRES_USER=petclinic \
POSTGRES_PASS=petclinic \
java -jar target/spring-petclinic-rest-4.0.2.jar \
  --spring.profiles.active=postgres,jdbc \
  --petclinic.security.enable=true \
  --spring.docker.compose.enabled=false \
  --server.port=19966 >"$APP_LOG" 2>&1 &
APP_PID=$!

READY_OK=0
for i in $(seq 1 60); do
  if ! kill -0 "$APP_PID" 2>/dev/null; then
    echo "Process exited early! Tail of log:"
    tail -n 50 "$APP_LOG"
    exit 1
  fi
  CODE=$(curl -s -o /dev/null -w '%{http_code}' -u admin:admin http://127.0.0.1:19966/petclinic/actuator/health || echo 000)
  if [ "$CODE" = "200" ]; then
    READY_OK=1
    break
  fi
  sleep 1
done

if [ "$READY_OK" != "1" ]; then
  echo "Timed out waiting for ready! Tail of log:"
  tail -n 60 "$APP_LOG"
  exit 1
fi

echo "=== [pilot] READY CHECK ==="
UNAUTH_HEALTH=$(curl -s -o /tmp/t3_h_unauth -w '%{http_code}' http://127.0.0.1:19966/petclinic/actuator/health)
AUTH_HEALTH=$(curl -s -o /tmp/t3_h_auth -w '%{http_code}' -u admin:admin http://127.0.0.1:19966/petclinic/actuator/health)
echo "Unauth health: HTTP $UNAUTH_HEALTH"
echo "Auth health:   HTTP $AUTH_HEALTH body=$(cat /tmp/t3_h_auth)"
rm -f /tmp/t3_h_unauth /tmp/t3_h_auth

echo "=== [pilot] T10 OPERATION 1: JDBC WRITE ==="
OWNERS_BEFORE=$(docker exec "$PG_NAME" psql -U petclinic -d petclinic -tAc "SELECT count(*) FROM owners;")
OP1_HEADERS="$JAGO_CACHE/op1.headers"
OP1_BODY="$JAGO_CACHE/op1.body"
OP1_CODE=$(curl -s -D "$OP1_HEADERS" -o "$OP1_BODY" -w '%{http_code}' \
  -u admin:admin \
  -H 'Content-Type: application/json' \
  -X POST http://127.0.0.1:19966/petclinic/api/owners \
  -d '{"firstName":"George","lastName":"Franklin","address":"110 W. Liberty St.","city":"Madison","telephone":"6085551023"}')
OWNERS_AFTER=$(docker exec "$PG_NAME" psql -U petclinic -d petclinic -tAc "SELECT count(*) FROM owners;")
echo "Op1 status: HTTP $OP1_CODE (owners before=$OWNERS_BEFORE after=$OWNERS_AFTER)"
grep -i '^location:' "$OP1_HEADERS" || true
echo "Op1 body: $(cat "$OP1_BODY")"

echo "=== [pilot] T10 OPERATION 2: ROLLBACK ==="
VISITS_BEFORE=$(docker exec "$PG_NAME" psql -U petclinic -d petclinic -tAc "SELECT count(*) FROM visits;")
# Clear marker in postgres log by checking timestamp
OP2_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ)
OP2_BODY="$JAGO_CACHE/op2.body"
OP2_CODE=$(curl -s -o "$OP2_BODY" -w '%{http_code}' \
  -u admin:admin \
  -H 'Content-Type: application/json' \
  -X POST http://127.0.0.1:19966/petclinic/api/owners/1/pets/999999/visits \
  -d '{"date":"2013-01-01","description":"rabies shot"}')
VISITS_AFTER=$(docker exec "$PG_NAME" psql -U petclinic -d petclinic -tAc "SELECT count(*) FROM visits;")
echo "Op2 status: HTTP $OP2_CODE (visits before=$VISITS_BEFORE after=$VISITS_AFTER)"
echo "Op2 body: $(cat "$OP2_BODY")"
echo "--- Postgres logs since $OP2_TIME ---"
docker logs --since "$OP2_TIME" "$PG_NAME" 2>&1 | tail -n 30

echo "=== [pilot] T10 OPERATION 3: DENIED ==="
OP3_BODY="$JAGO_CACHE/op3.body"
OP3_CODE=$(curl -s -o "$OP3_BODY" -w '%{http_code}' http://127.0.0.1:19966/petclinic/api/owners)
echo "Op3 status: HTTP $OP3_CODE body=$(cat "$OP3_BODY")"
OP3_AUTH_CODE=$(curl -s -o /dev/null -w '%{http_code}' -u admin:admin http://127.0.0.1:19966/petclinic/api/owners)
echo "Op3 authenticated control: HTTP $OP3_AUTH_CODE"

echo "=== [pilot] DONE ==="
