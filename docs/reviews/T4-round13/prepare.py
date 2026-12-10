"""Expand first-party classes for the independent tools; the sweep sees the original jar."""
import hashlib
import sys
import zipfile
from pathlib import Path
import subprocess

work, build, archive, old = map(Path, sys.argv[1:5])
prefix = sys.argv[5]
work.mkdir()
j = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()) / "bin"
with zipfile.ZipFile(archive) as jar:
    for name in jar.namelist():
        if name.startswith("BOOT-INF/"):
            jar.extract(name, work)
classes = work / "BOOT-INF/classes"
modules = {}
for path in sorted(classes.rglob("*.class")):
    modules[str(path.relative_to(classes))[:-6]] = "BOOT-INF/classes"
for lib in sorted((work / "BOOT-INF/lib").glob(prefix + "*.jar")):
    with zipfile.ZipFile(lib) as nested:
        for name in nested.namelist():
            if name.endswith(".class") and not name.startswith("META-INF/"):
                assert name[:-6] not in modules, name
                nested.extract(name, classes)
                modules[name[:-6]] = lib.name
(work / "modules.tsv").write_text("".join(f"{k}\t{v}\n" for k,v in sorted(modules.items())))
print("SHA256", hashlib.file_digest(archive.open("rb"), "sha256").hexdigest(), flush=True)
for binary, out in ((build/"bin/jago","new.json"), (old,"old.json")):
    subprocess.run([binary,"sweep","-o",out,archive],cwd=work,check=True)
with (work/"javap.txt").open("w") as out:
    files = sorted(classes.rglob("*.class"))
    for i in range(0,len(files),75):
        subprocess.run([j/"javap","-v","-c","-l","-p","-s",*files[i:i+75]],stdout=out,check=True)
with (work/"jdeps.txt").open("w") as out:
    subprocess.run([j/"jdeps","--multi-release","21","-verbose:class","-filter:none","--ignore-missing-deps","--class-path","BOOT-INF/lib/*","BOOT-INF/classes"],cwd=work,stdout=out,check=True)
