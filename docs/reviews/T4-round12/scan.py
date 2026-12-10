"""Ordinary cross-jar Spring component scan, launched from a Boot jar."""
import io
from pathlib import Path
import subprocess
import sys
import zipfile

work, binary, service = map(Path, sys.argv[1:])
src = Path(__file__).resolve().parent
java = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()) / "bin"
classes = work / "compiled-scan"
classes.mkdir(exist_ok=True)
subprocess.run([java / "javac", "-g", "-cp", str(work / "BOOT-INF/lib/*"), "-d", classes,
                src / "ScanApp.java", src / "Cookbook.java"], check=True)
dep = io.BytesIO()
with zipfile.ZipFile(dep, "w") as jar:
    jar.writestr("cookbook/", b"")
    jar.write(classes / "cookbook/Cookbook.class", "cookbook/Cookbook.class")
target = work / "recipe.jar"
with zipfile.ZipFile(service) as base, zipfile.ZipFile(target, "w") as jar:
    jar.writestr("META-INF/MANIFEST.MF", "Manifest-Version: 1.0\r\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\r\nStart-Class: recipe.ScanApp\r\n\r\n")
    for name in base.namelist():
        if name.startswith("org/springframework/boot/loader/") or name in ("BOOT-INF/", "BOOT-INF/classes/", "BOOT-INF/lib/"):
            jar.writestr(name, base.read(name))
        elif name.startswith("BOOT-INF/lib/") and name.split("/")[-1].startswith(
                ("spring-context-", "spring-expression-", "spring-aop-", "spring-beans-", "spring-core-",
                 "commons-logging-", "micrometer-observation-", "micrometer-commons-")):
            jar.writestr(name, base.read(name))
    jar.writestr("BOOT-INF/classes/recipe/", b"")
    jar.write(classes / "recipe/ScanApp.class", "BOOT-INF/classes/recipe/ScanApp.class")
    jar.writestr("BOOT-INF/lib/cookbook.jar", dep.getvalue())
with (work / "recipe.log").open("w") as log:
    subprocess.run([java / "java", "-verbose:class", "-jar", target], check=True, stdout=log, stderr=subprocess.STDOUT)
subprocess.run([binary, "sweep", "-o", work / "recipe.json", target], check=True)
