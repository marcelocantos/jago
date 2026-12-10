#!/usr/bin/env bash
set -euo pipefail
d=$(cd "$(dirname "$0")" && pwd)
root=$(scratch-root)
s="$root/jago-review-t4r15-data" w="$root/jago-review-t4r15" c="$root/jago-census"
j="$(/usr/libexec/java_home -v 21)/bin"
mkdir -p "$s/mvc"
cd "$s/mvc"
classes=$(mktemp -d "$PWD/compiled.XXXXXX")
"$j/javac" -g -proc:none -sourcepath '' -cp "$s/portal/BOOT-INF/lib/*" -d "$classes" "$d/CallbackApp.java"
python3 - "$c/mall-portal/src/mall-portal/target/mall-portal-1.0-SNAPSHOT.jar" "$classes" <<'PY'
from pathlib import Path
from zipfile import ZipFile
import sys
with ZipFile(sys.argv[1]) as ref, ZipFile("app.jar","w") as app:
    app.writestr("META-INF/MANIFEST.MF","Manifest-Version: 1.0\r\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\r\nStart-Class: review.web.CallbackApp\r\n\r\n")
    for n in ref.namelist():
        if n.startswith("org/springframework/boot/loader/") or n in ("BOOT-INF/","BOOT-INF/classes/","BOOT-INF/lib/") or (n.startswith("BOOT-INF/lib/") and n.endswith(".jar") and not Path(n).name.startswith("mall-")):
            app.writestr(n,ref.read(n))
    classes=Path(sys.argv[2])
    for f in sorted(classes.rglob("*")): app.write(f,"BOOT-INF/classes/"+str(f.relative_to(classes)))
PY
"$j/java" -XX:ActiveProcessorCount=2 "-Duser.home=$PWD" "-Djava.io.tmpdir=$PWD" -jar app.jar > run.log 2>&1
rg '^MVC_RESULT' run.log
GOMAXPROCS=2 "$w/bin/jago" sweep -o report.json app.jar
