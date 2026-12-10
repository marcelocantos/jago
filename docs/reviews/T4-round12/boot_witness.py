"""Repeat the standalone text/type-use counterexamples on single executable Boot archives."""
import json
from pathlib import Path
import subprocess
import sys
import zipfile

work, binary, service = map(Path, sys.argv[1:])
java = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()) / "bin/java"
libs = work / "BOOT-INF/lib"
cases = [("typeuse", "recipe.TypeUse", [next(libs.glob("jspecify-*.jar"))], [])]
for label, encoding in (("utf8", "utf-8"), ("utf16", "utf-16"), ("at", "utf-8"), ("above", "utf-8")):
    cases.append(("labels-" + label, "labels.LabelReader",
                  [work / "formatters.jar", next(libs.glob("spring-core-*.jar"))], [encoding]))
for name, start, dependencies, args in cases:
    target = work / f"boot-{name}.jar"
    with zipfile.ZipFile(target, "w") as jar, zipfile.ZipFile(service) as launcher, zipfile.ZipFile(work / f"{name}.jar") as app:
        jar.writestr("META-INF/MANIFEST.MF", f"Manifest-Version: 1.0\r\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\r\nStart-Class: {start}\r\n\r\n")
        for path in launcher.namelist():
            if path.startswith("org/springframework/boot/loader/") or path in ("BOOT-INF/", "BOOT-INF/classes/", "BOOT-INF/lib/"):
                jar.writestr(path, launcher.read(path))
        for path in app.namelist():
            if not path.startswith("META-INF/"):
                jar.writestr("BOOT-INF/classes/" + path, app.read(path), compress_type=zipfile.ZIP_DEFLATED)
        for dep in dependencies:
            jar.write(dep, "BOOT-INF/lib/" + dep.name, compress_type=zipfile.ZIP_STORED)
    result = subprocess.check_output([java, "-verbose:class", "-jar", target, *args], text=True)
    expectation = "TYPE ANNOTATION org.jspecify.annotations.Nullable" if name == "typeuse" else "LABEL PineApple"
    assert expectation in result.splitlines()
    out = work / ("boot-" + name + ".json")
    subprocess.run([binary, "sweep", "-o", out, target], check=True)
    report = json.loads(out.read_text())
    sites = [s for m in report["seam_members"] or [] if ".trimAllWhitespace(" in m["member"] for s in m["sites"]]
    assert not (report["unparsed_class_files"] or [])
    print(name, expectation, "kept", report["kept_library_classes"], "seam types", [t["type"] for t in report["seam_types"] or []], "sites", sites)
