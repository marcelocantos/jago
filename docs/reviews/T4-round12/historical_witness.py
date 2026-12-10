"""Record the seven fixed instructions and repeat the same loader with its resource in the dependency."""
import json
from pathlib import Path
import subprocess
import sys
import zipfile

runde, binary = map(Path, sys.argv[1:])
jars = runde / "jars"
lib = ":".join(map(str, sorted((runde / "lib").glob("*.jar"))))
java = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()) / "bin/java"
def witness(app, dep):
    return subprocess.check_output([java, "-verbose:class", "--add-exports=java.base/jdk.internal.misc=ALL-UNNAMED",
                                   "-cp", f"{app}:{dep}:{lib}", "rev.r11.lib.App"], text=True)
def find(report, cls, value):
    return [p for p in report["primitives"] if p["class"] == "rev/r11/lib/"+cls and
            p["primitive"] == "java/lang/Class.forName" and p["status"] == "static" and p["value"] == value]

run = witness(jars / "app.jar", jars / "lib.jar")
rep = json.loads((runde / "reports/app.json").read_text())
for cls, value in [("AnnHid","Float"),("DepLf","Double"),("DepCrlf","Byte"),("DepImp","Character"),
                   ("DepSvc","Compiler"),("DepComp","InheritableThreadLocal"),("Hid","Integer")]:
    hits = find(rep, cls, "java.lang."+value)
    assert len(hits) == 1 and f"rev.r11.lib.{cls} source:" in run
    p = hits[0]
    print(cls, p["member"], p["line"], p["pc"], p["value"], "loaded", sep="\t")
rel = "rev/r11/lib/Hid.clazz"
app, dep = jars / "depbody-app.jar", jars / "depbody-lib.jar"
with zipfile.ZipFile(jars / "app.jar") as source, zipfile.ZipFile(app, "w") as out:
    data = source.read(rel)
    for item in source.infolist():
        if item.filename != rel: out.writestr(item, source.read(item))
with zipfile.ZipFile(jars / "lib.jar") as source, zipfile.ZipFile(dep, "w") as out:
    for item in source.infolist(): out.writestr(item, source.read(item))
    out.writestr(rel, data)
run = witness(app, dep)
assert "clazz=hid" in run and "rev.r11.lib.Hid source: __JVM_DefineClass__" in run
report = runde / "reports/depbody.json"
subprocess.run([binary, "sweep", "-o", report, app, dep], check=True)
print("Hid.clazz in dependency; clazz=hid; rows", find(json.loads(report.read_text()), "Hid", "java.lang.Integer"))
