#!/usr/bin/env bash
set -euo pipefail

export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
SCRATCH="$(scratch-root)"
BASE="$SCRATCH/jago-review-t3-work"

echo "================================================================"
echo "=== [1/2] PIGGYMETRICS (Boot 2, Docker build+boot, Mongo+RabbitMQ) ==="
echo "================================================================"
(
  export JAGO_CACHE="$SCRATCH/jago-review-t3-cache-piggymetrics"
  mkdir -p "$JAGO_CACHE"
  MONGO_C="jago-review-t3-piggy-mongo"
  RABBIT_C="jago-review-t3-piggy-rabbit"
  APP_C="jago-review-t3-piggy-app"
  cleanup_piggy() {
    docker rm -f "$APP_C" "$RABBIT_C" "$MONGO_C" >/dev/null 2>&1 || true
  }
  trap cleanup_piggy EXIT
  cleanup_piggy

  cd "$BASE/piggymetrics"
  echo "[piggymetrics] building..."
  docker run --rm --label jago-review-t3=1 \
    -v "$PWD":/src -v "$JAGO_CACHE/m2":/root/.m2 -w /src \
    maven:3.9.9-eclipse-temurin-8 \
    mvn -B -DskipTests -pl notification-service -am package -Dmaven.repo.local=/root/.m2
  ls -la notification-service/target/notification-service.jar

  echo "[piggymetrics] starting mongo:7 and rabbitmq:3-management..."
  docker run -d --rm --name "$MONGO_C" --label jago-review-t3=1 -p 27018:27017 mongo:7
  docker run -d --rm --name "$RABBIT_C" --label jago-review-t3=1 -p 5673:5672 rabbitmq:3-management

  for i in $(seq 1 40); do
    if docker exec "$RABBIT_C" rabbitmq-diagnostics -q ping >/dev/null 2>&1; then
      break
    fi
    sleep 1
  done
  for i in $(seq 1 30); do
    if docker exec "$MONGO_C" mongosh --quiet --eval "db.runCommand({ ping: 1 }).ok" >/dev/null 2>&1; then
      break
    fi
    sleep 1
  done

  echo "[piggymetrics] booting..."
  docker run -d --rm --name "$APP_C" --label jago-review-t3=1 -p 18090:8000 \
    -e CONFIG_SERVICE_PASSWORD=dummy \
    -e NOTIFICATION_SERVICE_PASSWORD=dummy \
    -e SPRING_CLOUD_CONFIG_ENABLED=false \
    -e SPRING_CLOUD_CONFIG_FAIL_FAST=false \
    -v "$PWD/notification-service/target/notification-service.jar":/app/app.jar \
    eclipse-temurin:8-jre \
    java \
    -Dspring.cloud.config.enabled=false \
    -Dspring.cloud.config.fail-fast=false \
    -Deureka.client.enabled=false \
    -Deureka.client.register-with-eureka=false \
    -Deureka.client.fetch-registry=false \
    -jar /app/app.jar \
    --spring.rabbitmq.host=host.docker.internal \
    --spring.rabbitmq.port=5673 \
    --spring.rabbitmq.username=guest \
    --spring.rabbitmq.password=guest \
    --spring.data.mongodb.host=host.docker.internal \
    --spring.data.mongodb.port=27018 \
    --spring.data.mongodb.database=piggymetrics \
    --security.oauth2.resource.user-info-uri=http://127.0.0.1:9/uaa/users/current \
    --security.oauth2.client.client-id=notification-service \
    --security.oauth2.client.client-secret=dummy \
    --security.oauth2.client.access-token-uri=http://127.0.0.1:9/uaa/oauth/token \
    --security.oauth2.client.grant-type=client_credentials \
    --security.oauth2.client.scope=server \
    --server.port=8000 \
    --server.servlet.context-path=/notifications \
    --backup.cron='0 0 12 * * *' \
    --remind.cron='0 0 0 * * *' \
    --spring.mail.host=127.0.0.1 \
    --spring.mail.port=2525 \
    --spring.mail.username=dev-user \
    --spring.mail.password=dev-password

  READY=0
  for i in $(seq 1 90); do
    CODE=$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18090/notifications/actuator/health || echo 000)
    if [ "$CODE" = "401" ]; then
      READY=1
      echo "[piggymetrics] READY_OK HTTP $CODE (at ${i}s)"
      break
    fi
    if ! docker ps -q -f name="$APP_C" | grep -q .; then
      echo "[piggymetrics] Container exited early!"
      exit 1
    fi
    sleep 1
  done
  if [ "$READY" != "1" ]; then
    echo "[piggymetrics] READY_TIMEOUT; tail of app logs:"
    docker logs "$APP_C" 2>&1 | tail -n 50
    exit 1
  fi
  echo "[piggymetrics] RabbitMQ connections check:"
  docker exec "$RABBIT_C" rabbitmqctl list_connections name peer_host state 2>&1 || true
)

echo "================================================================"
echo "=== [2/2] KKFILEVIEW (Held-out, Boot 3, Docker build, host JDK 21) ==="
echo "================================================================"
(
  export JAGO_CACHE="$SCRATCH/jago-review-t3-cache-kkfileview"
  mkdir -p "$JAGO_CACHE"
  APP_PID=""
  cleanup_kk() {
    if [ -n "$APP_PID" ] && kill -0 "$APP_PID" 2>/dev/null; then
      kill "$APP_PID" 2>/dev/null || true
      wait "$APP_PID" 2>/dev/null || true
    fi
    pkill -f "soffice.*headless" 2>/dev/null || true
  }
  trap cleanup_kk EXIT

  cd "$BASE/kkfileview"
  echo "[kkfileview] building..."
  docker run --rm --label jago-review-t3=1 \
    -v "$PWD":/src -v "$JAGO_CACHE/m2":/root/.m2 -w /src \
    maven:3.9.9-eclipse-temurin-21 \
    mvn -B -DskipTests -pl server -am package -Dmaven.repo.local=/root/.m2
  ls -la server/target/kkFileView-5.0.3.jar

  echo "[kkfileview] booting on host JDK 21..."
  APP_LOG="$JAGO_CACHE/boot.log"
  java -jar server/target/kkFileView-5.0.3.jar --server.port=18089 >"$APP_LOG" 2>&1 &
  APP_PID=$!

  READY=0
  for i in $(seq 1 90); do
    if ! kill -0 "$APP_PID" 2>/dev/null; then
      echo "[kkfileview] Exited early! Tail of log:"
      tail -n 50 "$APP_LOG"
      exit 1
    fi
    CODE=$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18089/ || echo 000)
    if [ "$CODE" = "200" ]; then
      READY=1
      echo "[kkfileview] READY_OK HTTP $CODE (at ${i}s)"
      break
    fi
    sleep 1
  done
  if [ "$READY" != "1" ]; then
    echo "[kkfileview] READY_TIMEOUT; tail of log:"
    tail -n 50 "$APP_LOG"
    exit 1
  fi
)
echo "=== BATCH 1 COMPLETE ==="
