"""Exercise data selection using one inert marker class, always in a separate jar."""
import base64
import gzip
import json
from pathlib import Path
import subprocess
import sys
import zipfile

work, binary = map(Path, sys.argv[1:])
src = Path(__file__).resolve().parent
java = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()) / "bin"
classes = work / "compiled-resource"
classes.mkdir(exist_ok=True)
libs = str(work / "BOOT-INF/lib/*")
subprocess.run([java / "javac", "-g", "-cp", libs, "-d", classes, src / "Menu.java", src / "ResourceReader.java"], check=True)
name = b"menu.Menu"
plain = b"choice=" + name + b"\n"
xml = b'<beans xmlns="http://www.springframework.org/schema/beans" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://www.springframework.org/schema/beans https://www.springframework.org/schema/beans/spring-beans.xsd"><bean id="menu" class="menu.Menu"/></beans>'
cases = {
    "plain": plain, "split": b"", "utf16": name.decode().encode("utf-16"),
    "gzip": gzip.compress(name, mtime=0), "base64": base64.b64encode(name),
    "serialized": bytes.fromhex("aced000574") + len(name).to_bytes(2, "big") + name,
    "escaped": br"choice=menu.\u004denu", "yaml": b"item: &item menu.Menu\nuse: *item\n",
    "entity": b'<!DOCTYPE item [<!ENTITY suffix "Menu">]><item>menu.&suffix;</item>',
    "at-bound": plain + b"#" + b"x" * (8 * 1024**2 - 1 - len(plain)),
    "above-bound": plain + b"#" + b"x" * (8 * 1024**2 - len(plain)),
    "dependency-xml": b"", "nested": plain, "renamed": plain,
}
print("case\tselection bytes\tJVM\tmarker kept\tload status\tXML handoff")
for label, data in cases.items():
    dest = work / ("resource-" + label)
    dest.mkdir(exist_ok=True)
    app, dep = dest / "app.jar", dest / "menu.jar"
    with zipfile.ZipFile(app, "w", zipfile.ZIP_DEFLATED) as jar:
        jar.write(classes / "recipe/ResourceReader.class", "recipe/ResourceReader.class")
        jar.writestr("selection", data)
    with zipfile.ZipFile(dep, "w") as jar:
        if label == "nested":
            with zipfile.ZipFile(dest / "inner.jar", "w") as inner:
                inner.write(classes / "menu/Menu.class", "menu/Menu.class")
            jar.write(dest / "inner.jar", "inner.jar")
        else:
            jar.write(classes / "menu/Menu.class", "menu/Menu.clazz" if label == "renamed" else "menu/Menu.class")
        if label == "dependency-xml":
            jar.writestr("menu.xml", xml)
    with (dest / "jvm.log").open("w") as log:
        subprocess.run([java / "java", "-verbose:class", "-cp", f"{app}:{dep}:{libs}",
                        "recipe.ResourceReader", label, "Menu"], stdout=log, stderr=subprocess.STDOUT, check=True)
    result = [ln for ln in (dest / "jvm.log").read_text().splitlines() if ln.startswith(("TYPE ", "BEAN ", "MISSING "))]
    assert len(result) == 1
    # Include the context jar as a dependency so that sweep sees the seam.
    context = next((work / "BOOT-INF/lib").glob("spring-context-*.jar"))
    subprocess.run([binary, "sweep", "-o", dest / "sweep.json", app, dep, context], check=True, capture_output=True)
    rep = json.loads((dest / "sweep.json").read_text())
    status = {p["status"] for p in rep["primitives"] if p["class"] == "recipe/ResourceReader" and p["primitive"] == "java/lang/Class.forName"}
    assert status == {"open"}
    handoff = next(r["status"] for r in rep["seam_members"] if "GenericXmlApplicationContext.<init>" in r["member"])
    print(label, len(data), result[0], "menu/Menu" in (rep["kept_library_classes"] or []), "open", handoff, sep="\t")
