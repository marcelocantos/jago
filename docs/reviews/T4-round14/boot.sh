#!/usr/bin/env bash
set -euo pipefail
s=$1 c=$2 r=$3 n=$4
here=$(cd "$(dirname "$0")" && pwd)
cd "$s/$n"
compiler="$(/usr/libexec/java_home -v 21)/bin"
j=$compiler
mysql_port=$(docker port jago-review-t4r14-mysql 3306/tcp)
redis_port=$(docker port jago-review-t4r14-redis 6379/tcp)
launcher=org.springframework.boot.loader.PropertiesLauncher
case "$n" in
  mall) db=mall; jar="$c/mall-admin/src/mall-admin/target/mall-admin-1.0-SNAPSHOT.jar"; launcher=org.springframework.boot.loader.launch.PropertiesLauncher ;;
  lite) db=litemall; jar="$c/litemall/src/litemall-all/target/litemall-all-0.1.0-exec.jar"; j="$(/usr/libexec/java_home -v 1.8)/bin" ;;
  eladmin) db=eladmin; jar="$c/eladmin/src/eladmin/eladmin-system/target/eladmin-system-2.9.jar" ;;
esac
mkdir -p witness/META-INF
python3 "$here/listener.py" "$r/BootWitness.java" BootWitness.java
"$compiler/javac" -proc:none -sourcepath '' --release 8 -cp 'BOOT-INF/lib/*' -d witness *Witness.java
echo org.springframework.context.ApplicationListener=review.BootWitness > witness/META-INF/spring.factories
"$compiler/jar" cf listener.jar -C witness .
if [[ "$n" == eladmin ]]; then
  : > excluded.txt
else
  jq -r '.unreferenced_libraries[].jar' new.json > excluded.txt
fi
url="jdbc:mysql://$mysql_port/$db?useSSL=false&allowPublicKeyRetrieval=true&serverTimezone=UTC"
if [[ "$n" == eladmin ]]; then url="${url/jdbc:mysql/jdbc:p6spy:mysql}"; fi
# user.home confines application files to this disposable directory.
timeout 1200 "$j/java" -Xmx640m -XX:ActiveProcessorCount=3 "-Duser.home=$PWD" \
 "-javaagent:$s/scantrace/trace.jar" "-javaagent:$s/scantrace/library.jar=excluded.txt" \
 -Dspring.datasource.password= -Dspring.datasource.druid.password= -Dspring.data.redis.password= -Dspring.redis.password= \
 -verbose:class "-Dloader.path=$PWD/listener.jar" -cp "$jar" "$launcher" \
 --server.port=0 --server.address=127.0.0.1 --spring.datasource.url="$url" --spring.datasource.druid.url="$url" \
 --spring.datasource.username=root --spring.datasource.druid.username=root --spring.redis.host=127.0.0.1 --spring.redis.port="${redis_port##*:}" \
 --spring.data.redis.host=127.0.0.1 --spring.data.redis.port="${redis_port##*:}" > boot.log 2>&1
rg '^WITNESS_READY' boot.log
