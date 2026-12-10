#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
s=$1 c=$2 n=$3
cd "$s/$n"
mysql_port=$(docker port jago-review-t4r13-mysql 3306/tcp)
redis_port=$(docker port jago-review-t4r13-redis 6379/tcp)
compiler="$(/usr/libexec/java_home -v 21)/bin"
case $n in
  mall) db=mall; j="$compiler"; jar="$c/mall-admin/src/mall-admin/target/mall-admin-1.0-SNAPSHOT.jar"; launcher=org.springframework.boot.loader.launch.PropertiesLauncher ;;
  lite) db=litemall; j="$(/usr/libexec/java_home -v 1.8)/bin"; jar="$c/litemall/src/litemall-all/target/litemall-all-0.1.0-exec.jar"; launcher=org.springframework.boot.loader.PropertiesLauncher ;;
esac
if [[ "${REUSE_WITNESS:-0}" != 1 ]]; then
  mkdir -p witness/META-INF
  "$compiler/javac" -proc:none -sourcepath '' --release 8 -cp 'BOOT-INF/lib/*' -d witness "$here/BootWitness.java"
  echo org.springframework.context.ApplicationListener=review.BootWitness > witness/META-INF/spring.factories
  "$compiler/jar" cf listener.jar -C witness .
fi
url="jdbc:mysql://$mysql_port/$db?useSSL=false&allowPublicKeyRetrieval=true&serverTimezone=UTC"
"$j/java" -version
timeout 1800 "$j/java" -Xmx600m -XX:ActiveProcessorCount=3 -Dspring.datasource.password= -Dspring.datasource.druid.password= -Dspring.data.redis.password= -verbose:class "-Dloader.path=$PWD/listener.jar" -cp "$jar" "$launcher" \
  --server.port=0 --server.address=127.0.0.1 --spring.datasource.url="$url" --spring.datasource.druid.url="$url" \
  --spring.datasource.username=root --spring.datasource.druid.username=root \
  --spring.data.redis.host=127.0.0.1 --spring.data.redis.port="${redis_port##*:}" \
  --logging.level.org.springframework.context.annotation=TRACE --logging.level.org.mybatis.spring.mapper=TRACE \
  --logging.level.org.springframework.core.io.support.PathMatchingResourcePatternResolver=TRACE > "${BOOT_LOG:-boot.log}" 2>&1
rg '^WITNESS_READY' "${BOOT_LOG:-boot.log}"
