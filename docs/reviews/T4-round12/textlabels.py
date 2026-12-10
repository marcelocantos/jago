"""Check whether an ordinary configured formatter is swept at both sizes and encodings."""
from pathlib import Path
import subprocess
import sys
import json
import zipfile

work, binary = map(Path, sys.argv[1:])
src = Path(__file__).resolve().parent
java = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()) / "bin"
classes = work / "compiled-resource"
classes.mkdir(exist_ok=True)
spring = next((work / "BOOT-INF/lib").glob("spring-core-*.jar"))
subprocess.run([java / "javac", "-g", "-cp", spring, "-d", classes, src / "CompactLabel.java", src / "LabelReader.java"], check=True)
dep = work / "formatters.jar"
with zipfile.ZipFile(dep, "w") as jar:
    jar.write(classes / "presentation/CompactLabel.class", "presentation/CompactLabel.class")
text = "formatter=presentation.CompactLabel\n"
for label, encoding, fill in (("utf8", "utf-8", 0), ("utf16", "utf-16", 0),
                              ("at", "utf-8", 8*1024**2), ("above", "utf-8", 8*1024**2+1)):
    app = work / f"labels-{label}.jar"
    data = text.encode(encoding)
    if fill:
        data += b"#" + b"x" * (fill - len(data) - 1)
    with zipfile.ZipFile(app, "w", zipfile.ZIP_DEFLATED) as jar:
        jar.writestr("labels.properties", data)
        jar.write(classes / "labels/LabelReader.class", "labels/LabelReader.class")
    log = subprocess.check_output([java / "java", "-verbose:class", "-cp", f"{app}:{dep}:{spring}",
                                   "labels.LabelReader", encoding], text=True)
    assert "LABEL PineApple" in log and "presentation.CompactLabel source:" in log
    report = work / f"labels-{label}.json"
    subprocess.run([binary, "sweep", "-o", report, app, dep, spring], check=True, capture_output=True)
    rep = json.loads(report.read_text())
    sites = [s for r in rep["seam_members"] or [] if ".trimAllWhitespace(" in r["member"] for s in r["sites"]]
    print(label, len(data), "LABEL PineApple", "presentation/CompactLabel" in rep["kept_library_classes"], sites)
