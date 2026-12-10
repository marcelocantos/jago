#!/usr/bin/env bash
set -euo pipefail
d=$(cd "$(dirname "$0")" && pwd)
root=$(scratch-root)
c="$root/jago-census" s="$root/jago-review-t4r16-data" n=$1
j="$(/usr/libexec/java_home -v 21)/bin"
a="$c/reitti/cache/m2/org/ow2/asm"
mkdir -p "$s/life-$n"
cd "$s/life-$n"
cp "$a/asm/9.9/asm-9.9.jar" asm.jar
cp "$a/asm-commons/9.9/asm-commons-9.9.jar" commons.jar
mkdir -p agent listener/META-INF
"$j/javac" -cp 'asm.jar:commons.jar' -d agent "$d/LifeAgent.java"
printf 'Premain-Class: review.LifeAgent\nClass-Path: asm.jar commons.jar\n' > manifest
"$j/jar" cfm agent.jar manifest -C agent .
args=(--server.port=0 --server.address=127.0.0.1)
case "$n" in
rest) jar="$c/spring-petclinic-rest/src/target/spring-petclinic-rest-4.0.2.jar"; libs="$s/rest-w/exploded/BOOT-INF/lib";;
shenyu) jar="$c/shenyu/src/shenyu-admin/target/shenyu-admin.jar"; libs="$s/shenyu/BOOT-INF/lib"
export SHENYU_JWT_SECRETKEY=$(openssl rand -hex 48)
args+=(--spring.profiles.active=h2 '--spring.datasource.url=jdbc:h2:mem:review;DB_CLOSE_DELAY=-1;MODE=MySQL;' --shenyu.register.props.probeMode=local);;
esac
"$j/javac" -proc:none -cp "$libs/*" -d listener "$d/LifeListener.java"
echo 'org.springframework.context.ApplicationListener=review.LifeListener' > listener/META-INF/spring.factories
"$j/jar" cf listener.jar -C listener .
timeout 180 "$j/java" -Xmx768m -XX:ActiveProcessorCount=3 "-Duser.home=$PWD" "-Djava.io.tmpdir=$PWD" "-javaagent:$PWD/agent.jar" "-Dloader.path=$PWD/listener.jar" -cp "$jar" org.springframework.boot.loader.launch.PropertiesLauncher "${args[@]}" > boot.log 2>&1
rg '^LIFE_(READY|CLOSED)' boot.log
