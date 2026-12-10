#!/usr/bin/env bash
set -u
BASE="$(scratch-root)"
EMPTY_CACHE="$BASE/jago-review-t3r2-empty-cache"
rm -rf "$EMPTY_CACHE" && mkdir -p "$EMPTY_CACHE"
export JAGO_CACHE="$EMPTY_CACHE"

echo "=== Host environment check ==="
echo "PATH=$PATH"
command -v mvn || echo "mvn: NOT FOUND on host PATH"
echo "JAVA_HOME=${JAVA_HOME:-<unset>}"
java -version 2>&1 | head -n 1

echo ""
echo "=== 1. Verbatim reitti build (with empty JAGO_CACHE, no pre-unpacked maven) ==="
(
  cd "$BASE/jago-review-t3r2-reitti/repo"
  docker run --rm --label jago-review-t3=1 \
    -v "$PWD":/src -v "$JAGO_CACHE/m2":/root/.m2 -v "$JAGO_CACHE/maven":/opt/maven -w /src \
    eclipse-temurin:25-jdk \
    /opt/maven/bin/mvn -B -DskipTests package -Dmaven.repo.local=/root/.m2
) 2>&1
echo "reitti verbatim exit: $?"

echo ""
echo "=== 2. Verbatim metersphere build (host PATH, no mvn) ==="
(
  cd "$BASE/jago-review-t3r2-metersphere/repo"
  mkdir -p frontend/dist
  test -f frontend/dist/README-clerk.txt || echo placeholder > frontend/dist/README-clerk.txt
  mvn -B -DskipTests -pl backend/app -am package -Dmaven.repo.local="$JAGO_CACHE/m2"
) 2>&1
echo "metersphere verbatim exit: $?"

echo ""
echo "=== 3. Verbatim shenyu build (host PATH, no mvn) ==="
(
  cd "$BASE/jago-review-t3r2-shenyu/repo"
  mvn -B -DskipTests -Dmaven.javadoc.skip=true -Dcheckstyle.skip=true -Dspotless.check.skip=true \
    -pl shenyu-admin -am install -Dmaven.repo.local="$JAGO_CACHE/m2"
) 2>&1
echo "shenyu verbatim exit: $?"

echo ""
echo "=== 4. Verbatim wvp-gb28181-pro build (host PATH, no mvn) ==="
(
  cd "$BASE/jago-review-t3r2-wvp/repo"
  mvn -B -DskipTests package -Dmaven.repo.local="$JAGO_CACHE/m2"
) 2>&1
echo "wvp-gb28181-pro verbatim exit: $?"

rm -rf "$EMPTY_CACHE"
