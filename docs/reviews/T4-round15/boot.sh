#!/usr/bin/env bash
set -euo pipefail
d=$(cd "$(dirname "$0")" && pwd)
root=$(scratch-root)
s="$root/jago-review-t4r15-data" w="$root/jago-review-t4r15" c="$root/jago-census"
n=$1
j="$(/usr/libexec/java_home -v 21)/bin"
export JAVA_TOOL_OPTIONS=-XX:ActiveProcessorCount=3
cd "$s/$n"
mkdir -p witness/META-INF trace
python3 "$d/sidecar.py" "$w" "$PWD"
cp "$s/scantrace/asm.jar" .
"$j/javac" -proc:none -sourcepath '' -cp 'BOOT-INF/lib/*' -d witness BootWitness.java
echo 'org.springframework.context.ApplicationListener=review.BootWitness' > witness/META-INF/spring.factories
"$j/jar" cf listener.jar -C witness .
"$j/javac" -proc:none -sourcepath '' -cp asm.jar -d trace LibraryTrace.java
printf 'Premain-Class: review.LibraryTrace\nClass-Path: asm.jar\n' > manifest
"$j/jar" cfm trace.jar manifest -C trace .
cut -f1 modules.tsv > app-classes.txt
case "$n" in
shenyu)
 jar="$c/shenyu/src/shenyu-admin/target/shenyu-admin.jar"
 export SHENYU_JWT_SECRETKEY=$(openssl rand -hex 48)
 args=(--spring.profiles.active=h2 '--spring.datasource.url=jdbc:h2:mem:review;DB_CLOSE_DELAY=-1;MODE=MySQL;' --shenyu.register.props.probeMode=local) ;;
portal)
 jar="$c/mall-portal/src/mall-portal/target/mall-portal-1.0-SNAPSHOT.jar"
 mysql=$(docker port jago-review-t4r15-mysql 3306)
 redis=$(docker port jago-review-t4r15-redis 6379)
 mongo=$(docker port jago-review-t4r15-mongo 27017)
 rabbit=$(docker port jago-review-t4r15-rabbit 5672)
 args=("--spring.datasource.url=jdbc:mysql://$mysql/mall?useSSL=false&allowPublicKeyRetrieval=true&serverTimezone=UTC" --spring.datasource.username=root --spring.datasource.password= --spring.data.redis.host=127.0.0.1 "--spring.data.redis.port=${redis##*:}" --spring.data.redis.password= "--spring.data.mongodb.uri=mongodb://$mongo/mall" --spring.data.mongodb.host=127.0.0.1 "--spring.data.mongodb.port=${mongo##*:}" --spring.rabbitmq.host=127.0.0.1 "--spring.rabbitmq.port=${rabbit##*:}" --spring.rabbitmq.username=review --spring.rabbitmq.password=review) ;;
esac
timeout 240 "$j/java" -Xmx768m "-Duser.home=$PWD" "-Djava.io.tmpdir=$PWD" "-javaagent:$s/scantrace/trace.jar" "-javaagent:$PWD/trace.jar=app-classes.txt" "-Dloader.path=$PWD/listener.jar" -cp "$jar" org.springframework.boot.loader.launch.PropertiesLauncher --server.address=127.0.0.1 --server.port=0 "${args[@]}" > boot.log 2>&1
rg '^WITNESS_READY' boot.log
