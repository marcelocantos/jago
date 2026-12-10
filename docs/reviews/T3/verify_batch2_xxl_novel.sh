#!/usr/bin/env bash
set -euo pipefail

export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export PATH="$JAVA_HOME/bin:$PATH"
SCRATCH="$(scratch-root)"
BASE="$SCRATCH/jago-review-t3-work"

echo "================================================================"
echo "=== [1/2] XXL-JOB (Boot 4, Docker build, MySQL + init SQL) ==="
echo "================================================================"
(
  export JAGO_CACHE="$SCRATCH/jago-review-t3-cache-xxljob"
  mkdir -p "$JAGO_CACHE"
  MYSQL_C="jago-review-t3-xxl-mysql"
  APP_PID=""
  cleanup_xxl() {
    if [ -n "$APP_PID" ] && kill -0 "$APP_PID" 2>/dev/null; then
      kill "$APP_PID" 2>/dev/null || true
      wait "$APP_PID" 2>/dev/null || true
    fi
    docker rm -f "$MYSQL_C" >/dev/null 2>&1 || true
  }
  trap cleanup_xxl EXIT
  cleanup_xxl

  cd "$BASE/xxl-job"
  echo "[xxl-job] building..."
  docker run --rm --label jago-review-t3=1 \
    -v "$PWD":/src -v "$JAGO_CACHE/m2":/root/.m2 -w /src \
    maven:3.9.9-eclipse-temurin-21 \
    mvn -B -DskipTests -pl xxl-job-admin -am package -Dmaven.repo.local=/root/.m2
  ls -la xxl-job-admin/target/xxl-job-admin-3.5.1-SNAPSHOT.jar

  echo "[xxl-job] starting mysql:8.4..."
  docker run -d --rm --name "$MYSQL_C" --label jago-review-t3=1 \
    -p 13306:3306 \
    -e MYSQL_ROOT_PASSWORD=clerk \
    mysql:8.4

  for i in $(seq 1 60); do
    if docker exec "$MYSQL_C" mysqladmin ping -h 127.0.0.1 -uroot -pclerk --silent >/dev/null 2>&1; then
      break
    fi
    sleep 1
  done

  echo "[xxl-job] initializing SQL doc/db/tables_xxl_job.sql..."
  docker exec -i "$MYSQL_C" mysql -uroot -pclerk < doc/db/tables_xxl_job.sql

  echo "[xxl-job] booting on host JDK 21..."
  mkdir -p "$JAGO_CACHE/xxl-logs"
  APP_LOG="$JAGO_CACHE/boot.log"
  java -DLOG_HOME="$JAGO_CACHE/xxl-logs" -jar xxl-job-admin/target/xxl-job-admin-3.5.1-SNAPSHOT.jar --server.port=18080 \
    --spring.datasource.url="jdbc:mysql://127.0.0.1:13306/xxl_job?useUnicode=true&characterEncoding=UTF-8&autoReconnect=true&serverTimezone=Asia/Shanghai&allowPublicKeyRetrieval=true&useSSL=false" \
    --spring.datasource.username=root \
    --spring.datasource.password=clerk >"$APP_LOG" 2>&1 &
  APP_PID=$!

  READY=0
  for i in $(seq 1 60); do
    if ! kill -0 "$APP_PID" 2>/dev/null; then
      echo "[xxl-job] Exited early! Tail of log:"
      tail -n 50 "$APP_LOG"
      exit 1
    fi
    CODE=$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18080/ || echo 000)
    if [ "$CODE" = "302" ]; then
      READY=1
      echo "[xxl-job] READY_OK HTTP $CODE (at ${i}s)"
      break
    fi
    sleep 1
  done
  if [ "$READY" != "1" ]; then
    echo "[xxl-job] READY_TIMEOUT; tail of log:"
    tail -n 50 "$APP_LOG"
    exit 1
  fi
)

echo "================================================================"
echo "=== [2/2] NOVEL (Boot 3, host mvnw, MySQL + Redis requirepass) ==="
echo "================================================================"
(
  export JAGO_CACHE="$SCRATCH/jago-review-t3-cache-novel"
  mkdir -p "$JAGO_CACHE"
  MYSQL_C="jago-review-t3-novel-mysql"
  REDIS_C="jago-review-t3-novel-redis"
  APP_PID=""
  cleanup_novel() {
    if [ -n "$APP_PID" ] && kill -0 "$APP_PID" 2>/dev/null; then
      kill "$APP_PID" 2>/dev/null || true
      wait "$APP_PID" 2>/dev/null || true
    fi
    docker rm -f "$MYSQL_C" "$REDIS_C" >/dev/null 2>&1 || true
  }
  trap cleanup_novel EXIT
  cleanup_novel

  cd "$BASE/novel"
  echo "[novel] building..."
  chmod +x mvnw
  ./mvnw -B -DskipTests package -Dmaven.repo.local="$JAGO_CACHE/m2"
  ls -la target/novel-3.5.1-SNAPSHOT.jar

  echo "[novel] starting mysql:8.4 and redis:7-alpine..."
  docker run -d --rm --name "$MYSQL_C" --label jago-review-t3=1 \
    -p 13306:3306 \
    -e MYSQL_ROOT_PASSWORD=clerk \
    -e MYSQL_DATABASE=novel \
    mysql:8.4
  docker run -d --rm --name "$REDIS_C" --label jago-review-t3=1 \
    -p 16380:6379 \
    redis:7-alpine redis-server --requirepass test123456

  for i in $(seq 1 60); do
    if docker exec "$MYSQL_C" mysqladmin ping -h 127.0.0.1 -uroot -pclerk --silent >/dev/null 2>&1; then
      break
    fi
    sleep 1
  done

  echo "[novel] booting on host JDK 21..."
  APP_LOG="$JAGO_CACHE/boot.log"
  AI_API_KEY=dummy-clerk-not-a-real-key \
  java -jar target/novel-3.5.1-SNAPSHOT.jar --server.port=18087 \
    --spring.datasource.url="jdbc:mysql://127.0.0.1:13306/novel?useUnicode=true&characterEncoding=utf-8&useSSL=false&serverTimezone=Asia/Shanghai&allowPublicKeyRetrieval=true" \
    --spring.datasource.username=root \
    --spring.datasource.password=clerk \
    --spring.data.redis.host=127.0.0.1 \
    --spring.data.redis.port=16380 \
    --spring.data.redis.password=test123456 \
    --spring.elasticsearch.enabled=false \
    --spring.shardingsphere.enabled=false \
    --spring.amqp.enabled=false \
    --spring.ai.openai.api-key=dummy-clerk-not-a-real-key >"$APP_LOG" 2>&1 &
  APP_PID=$!

  READY=0
  for i in $(seq 1 60); do
    if ! kill -0 "$APP_PID" 2>/dev/null; then
      echo "[novel] Exited early! Tail of log:"
      tail -n 50 "$APP_LOG"
      exit 1
    fi
    CODE=$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18087/actuator/health || echo 000)
    if [ "$CODE" = "401" ]; then
      READY=1
      echo "[novel] READY_OK HTTP $CODE (at ${i}s)"
      break
    fi
    sleep 1
  done
  if [ "$READY" != "1" ]; then
    echo "[novel] READY_TIMEOUT; tail of log:"
    tail -n 50 "$APP_LOG"
    exit 1
  fi
)
echo "=== BATCH 2 COMPLETE ==="
