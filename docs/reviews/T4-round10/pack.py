#!/usr/bin/env python3
"""Round 10 review driver.

Builds the seed jars, runs them on the JVM, and sweeps them with the
pinned jago binary. Jars and reports go to the scratch directory given
as argv[1]. Nothing here is part of the module build.

Usage: pack.py <scratch-dir>
"""

import os
import shutil
import subprocess
import sys
import zipfile
from pathlib import Path

REPO = Path("/Users/marcelo/work/github.com/marcelocantos/jago")
SRC = REPO / "docs/reviews/T4-round10/src"
EMIT = REPO / "docs/reviews/T4-round10/emit.go"
BUILD = Path("/Volumes/Storage/worktrees/jago-review-t4r10-build")
HIST = Path("/Volumes/Storage/worktrees/jago-review-t4r10-hist")
SP = Path("/Volumes/Storage/worktrees/jago-review-t4r10-sp")
PET = Path("/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar")
JDK25 = Path("/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home/bin/java")
JAGO = HIST / "jago"

JAVA_HOME = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip())
JAVAC = str(JAVA_HOME / "bin/javac")
JAVA = str(JAVA_HOME / "bin/java")
JAR = str(JAVA_HOME / "bin/jar")


def main():
    if len(sys.argv) != 2:
        sys.exit("usage: pack.py <scratch-dir>")
    dest = Path(sys.argv[1])
    if dest.exists():
        shutil.rmtree(dest)
    classes = dest / "classes"
    jars = dest / "jars"
    reports = dest / "reports"
    for p in (classes, jars, reports):
        p.mkdir(parents=True)
    lib = extract_libs(dest / "lib")
    cp = lambda *names: ":".join(str(lib[n]) for n in names)
    compile_all(classes, cp)
    emit(dest / "craft")
    built = package(dest, classes, jars, lib)
    witness(dest, built, lib)
    sweep_all(reports, built)
    digest(reports, dest / "digest.txt")
    print("PACK DONE", dest)


def extract_libs(lib):
    lib.mkdir(parents=True)
    want = {
        "spring-core-7.1.0.jar",
        "spring-beans-7.1.0.jar",
        "spring-context-7.1.0.jar",
        "spring-expression-7.1.0.jar",
        "spring-aop-7.1.0.jar",
        "spring-boot-4.2.0.jar",
        "spring-boot-autoconfigure-4.2.0.jar",
        "slf4j-api-2.0.20.jar",
        "logback-classic-1.6.6.jar",
        "logback-core-1.6.6.jar",
        "snakeyaml-2.7.jar",
    }
    found = {}
    # Prefer jars already extracted beside the launcher.
    for p in SP.rglob("*.jar"):
        if p.name in want:
            found[p.name] = p
    missing = want - set(found)
    if missing:
        with zipfile.ZipFile(PET) as z:
            for name in z.namelist():
                base = os.path.basename(name)
                if base in missing:
                    target = lib / base
                    target.write_bytes(z.read(name))
                    found[base] = target
                    missing.discard(base)
    if missing:
        sys.exit("missing jars: " + " ".join(sorted(missing)))
    return found


def javac(dest, sources, classpath="", preview=False):
    dest.mkdir(parents=True, exist_ok=True)
    cmd = [JAVAC, "--release", "21", "-g", "-d", str(dest)]
    if preview:
        cmd.append("--enable-preview")
    if classpath:
        cmd += ["-cp", classpath]
    cmd += [str(s) for s in sources]
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode != 0:
        sys.stderr.write(r.stdout + r.stderr)
        sys.exit("javac failed for " + str(sources[0]))


def sources(*parts):
    root = SRC.joinpath(*parts)
    return sorted(root.rglob("*.java"))


def compile_all(classes, cp):
    spring_ctx = cp("spring-context-7.1.0.jar", "spring-beans-7.1.0.jar", "spring-core-7.1.0.jar", "spring-expression-7.1.0.jar", "spring-aop-7.1.0.jar")
    core = cp("spring-core-7.1.0.jar")
    boot = cp("spring-boot-4.2.0.jar", "spring-boot-autoconfigure-4.2.0.jar", "spring-context-7.1.0.jar", "spring-beans-7.1.0.jar", "spring-core-7.1.0.jar")
    logs = cp("logback-classic-1.6.6.jar", "logback-core-1.6.6.jar", "slf4j-api-2.0.20.jar")
    launcher = str(SP)

    def one(name, files, classpath=""):
        javac(classes / name, files, classpath)

    one("kind-base", sources("kind", "base"))
    one("kind-v21", sources("kind", "v21") + sources("lib"), spring_ctx)
    one("parent-base", sources("parent", "base"))
    one("parent-v21", sources("parent", "v21"), spring_ctx)
    one("loader-base", sources("loader", "base"))
    one("loader-v21", sources("loader", "v21"))
    for part in ("base", "v17", "v21", "v25"):
        one("split-" + part, sources("split", part))
    one("two-v21", sources("twover", "v21"))
    one("two-v9", sources("twover", "v9"))
    one("mr-base", sources("mrbody", "base"))
    one("mr-v21", sources("mrbody", "v21"))
    one("old", sources("old"))
    one("plain-base", sources("plain", "base"))
    one("plain-v21", sources("plain", "v21"))
    one("shadow-base", sources("shadow", "base"))
    one("shadow-v21", sources("shadow", "v21"))
    one("shadow-late", sources("shadow", "late"))
    keep = [p for p in sources("keep") if p.name != "OnName.java"]
    one("keep", keep)
    one("onname", [SRC / "keep/rev/r10/OnName.java"], boot)
    one("nat", [p for p in sources("nat") if p.name != "Foreign.java"])
    # java.lang.foreign is preview on JDK 21.
    javac(classes / "nat-foreign", [SRC / "nat/rev/r10/Foreign.java"], preview=True)
    one("launch", [SRC / "launch/rev/r10/MyLaunch.java", SRC / "launch/rev/r10/SubProp.java"], launcher)
    one("startlib", [SRC / "launch/rev/r10/lib/StartLib.java"])
    one("opens", [SRC / "launch/rev/r10/Opens.java"])
    one("war-lib", sources("war", "lib"))
    one("war-prov", sources("war", "prov"))
    one("war-app", sources("war", "rev"), str(classes / "war-lib") + ":" + str(classes / "war-prov"))
    for part in ("a", "b", "c"):
        one("idx-" + part, sources("idx", part))
    one("idx-app", sources("idx", "app"), str(classes / "idx-a"))
    one("side", sources("ncp", "side"))
    one("ncp-lib", sources("ncp", "lib"), str(classes / "side"))
    one("ncp-app", sources("ncp", "app"), str(classes / "ncp-lib"))
    one("bootdup-first", sources("bootdup", "first"))
    one("bootdup-last", sources("bootdup", "last"))
    one("mark", [SRC / "reg/rev/r10/Mark.java"])
    one("reg-lib", sources("reg", "rev", "r10", "lib"), str(classes / "mark"))
    one("showfact", [SRC / "reg/rev/r10/ShowFact.java"], core + ":" + str(classes / "mark"))
    one("showimp", [SRC / "reg/rev/r10/ShowImp.java"], boot)
    one("marker", [SRC / "svc/rev/r10/Marker.java"])
    one("svc", sources("svc", "rev", "r10", "lib") + [SRC / "svc/rev/r10/SvcUse.java"], str(classes / "marker"))
    one("xml", [SRC / "res/rev/r10/XmlMain.java"], spring_ctx)
    one("xmlhid", [SRC / "res/rev/r10/lib/XmlHid.java"])
    one("loghid", [SRC / "res/rev/r10/lib/LogHid.java"], logs)
    one("logmain", [SRC / "res/rev/r10/LogMain.java"], cp("slf4j-api-2.0.20.jar"))
    one("prophid", [SRC / "res/rev/r10/lib/PropHid.java"])
    one("propapp", [SRC / "res/rev/r10/PropApp.java"], boot)
    one("cp-base", [SRC / "cp/rev/r10/CpEntry.java", SRC / "cp/rev/r10/Host.java"])
    one("cp-v21", sources("cp", "v21"))
    body_cp = ":".join(
        str(classes / g)
        for g in ("kind-base", "loader-base", "mr-base", "parent-base", "shadow-base", "split-base", "two-v21")
    )
    one("app", sources("app"), body_cp)
    drive = classes / "Drive.java"
    drive.write_text(
        "public class Drive {\n"
        "  public static void main(String[] args) throws Exception {\n"
        "    for (String n : args) {\n"
        "      try {\n"
        "        Class<?> c = Class.forName(n);\n"
        "        System.out.println(n + \" \" + c.getMethod(\"hit\").invoke(null));\n"
        "      } catch (Throwable t) {\n"
        "        Throwable c = t.getCause() == null ? t : t.getCause();\n"
        "        System.out.println(n + \" ERR \" + c.getClass().getName());\n"
        "      }\n"
        "    }\n"
        "  }\n"
        "}\n"
    )
    javac(classes / "drive", [drive])
    loop = classes / "Loop.java"
    loop.write_text(
        "public class Loop {\n"
        "  public static void main(String[] args) throws Exception {\n"
        "    Class.forName(args[0]).getMethod(args[1]).invoke(null);\n"
        "  }\n"
        "}\n"
    )
    javac(classes / "loop", [loop])
    print("compiled")


def emit(dest):
    dest.mkdir(parents=True)
    r = subprocess.run(
        ["go", "run", "-tags", "t4review", str(EMIT), str(dest)],
        cwd=BUILD,
        env={**os.environ, "GOWORK": "off"},
        capture_output=True,
        text=True,
    )
    if r.returncode != 0:
        sys.stderr.write(r.stdout + r.stderr)
        sys.exit("emit failed")
    print("emitted")


def write_zip(path, entries, manifest=None):
    path.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(path, "w") as z:
        if manifest is not None:
            if isinstance(manifest, str):
                manifest = manifest.encode()
            if not manifest.endswith(b"\n"):
                manifest += b"\n"
            info = zipfile.ZipInfo("META-INF/MANIFEST.MF")
            z.writestr(info, manifest)
        for name, data, stored in entries:
            info = zipfile.ZipInfo(name)
            info.compress_type = zipfile.ZIP_STORED if stored else zipfile.ZIP_DEFLATED
            z.writestr(info, data)


def tree_entries(root, prefix="", stored=False):
    out = []
    if not root.exists():
        return out
    for p in sorted(root.rglob("*")):
        if p.is_file():
            out.append((prefix + p.relative_to(root).as_posix(), p.read_bytes(), stored))
    return out


def file_entry(classes, group, suffix, prefix=""):
    path = classes / group / suffix
    return (prefix + suffix, path.read_bytes(), False)


def launcher_entries():
    root = SP / "org/springframework/boot/loader"
    return tree_entries(root, "org/springframework/boot/loader/")


MR = "Manifest-Version: 1.0\nMulti-Release: true\n"

BOOT = (
    "Manifest-Version: 1.0\n"
    "Main-Class: org.springframework.boot.loader.launch.JarLauncher\n"
    "Start-Class: {start}\n"
    "Spring-Boot-Version: 4.2.0\n"
    "Spring-Boot-Classes: BOOT-INF/classes/\n"
    "Spring-Boot-Lib: BOOT-INF/lib/\n"
)


def package(dest, classes, jars, lib):
    built = {}

    def add(name, entries, manifest=None):
        path = jars / name
        write_zip(path, entries, manifest)
        built[name] = path
        return path

    def cls(group, suffix, prefix=""):
        return file_entry(classes, group, suffix, prefix)

    # Versioned bodies whose superclass, annotations or loader-ness differ.
    def mr_app(name, base_group, ver_group, extra, callers):
        entries = []
        entries += tree_entries(classes / base_group, "")
        entries += [( "META-INF/versions/21/" + n, d, s) for n, d, s in tree_entries(classes / ver_group)]
        for g in extra:
            entries += tree_entries(classes / g)
        for c in callers:
            entries.append(cls("app", c))
        add(name, entries, MR)

    mr_app("kind.jar", "kind-base", "kind-v21", ["lib"], ["rev/r10/CallKind.class"])
    # kind-v21 tree also contains FromVar; base tree does not. The version
    # prefix above versions FromVar too, and the unversioned copy is absent,
    # so the highest version stands for FromVar. Copy FromVar unversioned as well
    # by not double-counting: tree of kind-v21 includes FromVar under rev/r10/lib.
    # That is intended.
    mr_app("parent.jar", "parent-base", "parent-v21", [], ["rev/r10/CallParent.class"])
    mr_app("loader.jar", "loader-base", "loader-v21", [], ["rev/r10/CallLoader.class"])

    # Split across two jars. The earlier jar has the class only at 25.
    early = []
    early += [("META-INF/versions/25/" + n, d, s) for n, d, s in tree_entries(classes / "split-v25")]
    add("split-early.jar", early, MR)
    late = tree_entries(classes / "split-base")
    late += [("META-INF/versions/21/" + n, d, s) for n, d, s in tree_entries(classes / "split-v21")]
    late += [("META-INF/versions/17/" + n, d, s) for n, d, s in tree_entries(classes / "split-v17")]
    add("split-late.jar", late, MR)
    add("split-app.jar", [cls("app", "rev/r10/CallSplit.class")])

    # Two versions in one jar, no base.
    two = [("META-INF/versions/21/" + n, d, s) for n, d, s in tree_entries(classes / "two-v21")]
    two += [("META-INF/versions/9/" + n, d, s) for n, d, s in tree_entries(classes / "two-v9")]
    two.append(cls("app", "rev/r10/CallTwo.class"))
    add("twover.jar", two, MR)

    def mr_body(name, manifest):
        entries = tree_entries(classes / "mr-base")
        entries += [("META-INF/versions/21/" + n, d, s) for n, d, s in tree_entries(classes / "mr-v21")]
        entries.append(cls("app", "rev/r10/CallMr.class"))
        add(name, entries, manifest)

    mr_body("mr-std.jar", MR)
    mr_body("mr-case.jar", "Manifest-Version: 1.0\nmulti-release: TRUE\n")
    mr_body("mr-cont.jar", "Manifest-Version: 1.0\nMulti-Release: tr\n ue\n")
    mr_body("mr-tab.jar", "Manifest-Version: 1.0\nMulti-Release: tr\n\tue\n")
    mr_body(
        "mr-perentry.jar",
        "Manifest-Version: 1.0\n\nName: rev/r10/MrBody.class\nMulti-Release: true\n",
    )
    mr_body("mr-bom.jar", b"\xef\xbb\xbfManifest-Version: 1.0\nMulti-Release: true\n")

    # Version directories the JVM does not treat as versions.
    odd = tree_entries(classes / "mr-base")
    odd.append(cls("app", "rev/r10/CallMr.class"))
    for group, ver in (("old", "8"), ("old", "abc"), ("old", "09")):
        # TooOld, NotNum and PadNine share the old tree. Place each class
        # in the directory named for it.
        pass
    odd.append(("META-INF/versions/8/rev/r10/TooOld.class", (classes / "old/rev/r10/TooOld.class").read_bytes(), False))
    odd.append(("META-INF/versions/abc/rev/r10/NotNum.class", (classes / "old/rev/r10/NotNum.class").read_bytes(), False))
    odd.append(("META-INF/versions/09/rev/r10/PadNine.class", (classes / "old/rev/r10/PadNine.class").read_bytes(), False))
    add("oddver.jar", odd, MR)

    plain = tree_entries(classes / "plain-base")
    plain += [("META-INF/versions/21/" + n, d, s) for n, d, s in tree_entries(classes / "plain-v21")]
    add("plain.jar", plain, MR + "Main-Class: rev.r10.PlainApp\n")

    sh_early = tree_entries(classes / "shadow-base")
    sh_early += [("META-INF/versions/21/" + n, d, s) for n, d, s in tree_entries(classes / "shadow-v21")]
    add("shadow-early.jar", sh_early, MR)
    add("shadow-late.jar", tree_entries(classes / "shadow-late"))
    add("shadow-app.jar", [cls("app", "rev/r10/CallShadow.class")])

    # Kept closure. Hidden classes sit in the same jar, so a string that
    # fails to keep them is visible as a missing init only on the JVM;
    # the sweep of an app jar keeps every class in it. The dependency
    # form is the one that can drop a class.
    def dep_pair(app_name, app_groups, dep_name, dep_groups, manifest=None):
        app_e = []
        for g in app_groups:
            app_e += tree_entries(classes / g)
        dep_e = []
        for g in dep_groups:
            dep_e += tree_entries(classes / g)
        add(app_name, app_e, manifest)
        add(dep_name, dep_e)

    dep_pair("keep-app.jar", ["keep", "onname"], "keep-lib.jar", [])
    # Rebuild keep so the hidden classes are only in the dependency.
    # The keep tree compiled hidden classes next to the callers. Split them.
    app_e = []
    dep_e = []
    for p in (classes / "keep").rglob("*.class"):
        rel = p.relative_to(classes / "keep").as_posix()
        bucket = dep_e if "/lib/" in "/" + rel else app_e
        bucket.append((rel, p.read_bytes(), False))
    app_e += tree_entries(classes / "onname")
    add("keep-app.jar", app_e)
    add("keep-lib.jar", dep_e)

    add("nat.jar", tree_entries(classes / "nat") + tree_entries(dest / "craft/rev"))
    # ByName must be reachable only by the string in KeepByName.
    by = (classes / "nat/rev/r10/lib/ByName.class").read_bytes()
    nat_app = [e for e in tree_entries(classes / "nat") if not e[0].endswith("ByName.class")]
    nat_app += tree_entries(classes / "nat-foreign")
    nat_app += tree_entries(dest / "craft/rev")
    add("nat-app.jar", nat_app)
    add("byname.jar", [("rev/r10/lib/ByName.class", by, False)])

    add("craft-bad.jar", tree_entries(dest / "craft/bad"))
    # A class the parser rejects, under a version directory.
    broken = (dest / "craft/bad/Broken.class").read_bytes()
    add(
        "craft-verbad.jar",
        tree_entries(classes / "mr-base")
        + [("META-INF/versions/21/rev/r10/Broken.class", broken, False)],
        MR,
    )
    add("tri.jar", [])  # replaced below from the emitter's own zip
    shutil.copy(dest / "craft/tri.jar", jars / "tri.jar")
    built["tri.jar"] = jars / "tri.jar"

    # Registration files. Classes live in the dependency; the file the
    # framework reads lives where the case says.
    reg = tree_entries(classes / "reg-lib")
    add("reg-classes.jar", reg)
    fact_app = tree_entries(classes / "showfact")
    # Two entries of the same factories file. First names FactFirst.
    first = b"rev.r10.Mark=rev.r10.lib.FactFirst\n"
    last = b"rev.r10.Mark=rev.r10.lib.FactLast\n"
    fact_app.append(("META-INF/spring.factories", first, False))
    fact_app.append(("META-INF/spring.factories", last, False))
    add("fact-dup-app.jar", fact_app)

    # Both entries in the dependency. The loader appends every copy.
    dep_dup = list(reg)
    dep_dup.append(("META-INF/spring.factories", first, False))
    dep_dup.append(("META-INF/spring.factories", last, False))
    add("fact-dup-dep.jar", dep_dup)
    add("showfact.jar", tree_entries(classes / "showfact"))

    # Versioned factories and imports in a dependency jar.
    base_f = b"rev.r10.Mark=rev.r10.lib.BaseReg\n"
    ver_f = b"rev.r10.Mark=rev.r10.lib.VerReg\n"
    imp_name = "META-INF/spring/org.springframework.boot.autoconfigure.AutoConfiguration.imports"
    ver_entries = list(reg)
    ver_entries.append(("META-INF/spring.factories", base_f, False))
    ver_entries.append(("META-INF/versions/21/META-INF/spring.factories", ver_f, False))
    ver_entries.append((imp_name, b"rev.r10.lib.BaseImport\n", False))
    ver_entries.append(("META-INF/versions/21/" + imp_name, b"rev.r10.lib.VerImport\n", False))
    ver_entries += tree_entries(classes / "svc")
    ver_entries += tree_entries(classes / "marker")
    ver_entries.append(("META-INF/services/rev.r10.Marker", b"rev.r10.lib.SvcProv\n", False))
    ver_entries.append(("META-INF/versions/21/META-INF/services/rev.r10.Marker", b"rev.r10.lib.SvcProv\n", False))
    add("ver-reg.jar", ver_entries, MR)
    add("showimp.jar", tree_entries(classes / "showimp"))
    svc_app = [
        e
        for e in tree_entries(classes / "svc") + tree_entries(classes / "marker")
        if not e[0].endswith("SvcProv.class")
    ]
    add("svc.jar", svc_app)

    # Data files in the application jar, beside the class that reads them
    # and the class they name. The named class is an application class too,
    # so a second jar holds it when the question is whether the file keeps it.
    xml_app = tree_entries(classes / "xml")
    xml_app.append(("beans.xml", (SRC / "res/beans.xml").read_bytes(), False))
    add("xml-app.jar", xml_app)
    add("xml-hid.jar", tree_entries(classes / "xmlhid"))
    log_app = tree_entries(classes / "logmain")
    log_app.append(("logback.xml", (SRC / "res/logback.xml").read_bytes(), False))
    add("log-app.jar", log_app)
    add("log-hid.jar", tree_entries(classes / "loghid"))
    prop_app = tree_entries(classes / "propapp")
    prop_app.append(("application.properties", (SRC / "res/application.properties").read_bytes(), False))
    add("prop-app.jar", prop_app)
    add("prop-hid.jar", tree_entries(classes / "prophid"))

    # Class-Path on a plain jar, pointing at a multi-release jar.
    cp_mr = tree_entries(classes / "cp-base")
    # Host and the base CpEntry. The versioned body is the other jar.
    host = [e for e in tree_entries(classes / "cp-base") if e[0].endswith("Host.class") or e[0].endswith("CpEntry.class")]
    add("host.jar", host, "Manifest-Version: 1.0\nMain-Class: rev.r10.Host\nClass-Path: cp-mr.jar\n")
    mr_entries = [("META-INF/versions/21/" + n, d, s) for n, d, s in tree_entries(classes / "cp-v21")]
    # A base body so a runtime that ignores the attribute still loads something.
    base_cp = [e for e in tree_entries(classes / "cp-base") if e[0].endswith("CpEntry.class")]
    add("cp-mr.jar", base_cp + mr_entries, MR)

    # Boot jars. Nested jars are stored.
    launch = launcher_entries()

    def nested(name, path):
        return ("BOOT-INF/lib/" + name, path.read_bytes(), True)

    def boot(name, start, app_entries, libs, manifest=None, root_entries=None, index=None):
        entries = list(launch)
        entries += [("BOOT-INF/classes/" + n, d, False) for n, d, _s in app_entries]
        for lib_name, lib_path in libs:
            entries.append(nested(lib_name, lib_path))
        if root_entries:
            entries += root_entries
        mf = manifest or BOOT.format(start=start)
        if index is not None:
            body = "".join('- "%s"\n' % line for line in index)
            entries.append(("BOOT-INF/classpath.idx", body.encode(), False))
            if "Spring-Boot-Classpath-Index" not in mf:
                mf += "Spring-Boot-Classpath-Index: BOOT-INF/classpath.idx\n"
        add(name, entries, mf)

    add("startlib.jar", tree_entries(classes / "startlib"))
    boot("boot-start.jar", "rev.r10.lib.StartLib", [], [("startlib.jar", jars / "startlib.jar")])

    # Custom launcher at the jar root. BOOT-INF makes the archive a boot jar
    # so the sweep skips root classes.
    my = (classes / "launch/rev/r10/MyLaunch.class").read_bytes()
    sub = (classes / "launch/rev/r10/SubProp.class").read_bytes()
    boot(
        "boot-mylaunch.jar",
        "rev.r10.MyLaunch",
        [],
        [],
        manifest=(
            "Manifest-Version: 1.0\n"
            "Main-Class: rev.r10.MyLaunch\n"
            "Start-Class: rev.r10.MyLaunch\n"
            "Spring-Boot-Version: 4.2.0\n"
            "Spring-Boot-Classes: BOOT-INF/classes/\n"
            "Spring-Boot-Lib: BOOT-INF/lib/\n"
        ),
        root_entries=[("rev/r10/MyLaunch.class", my, False)],
    )
    boot(
        "boot-subprop.jar",
        "rev.r10.SubProp",
        [],
        [],
        manifest=(
            "Manifest-Version: 1.0\n"
            "Main-Class: rev.r10.SubProp\n"
            "Spring-Boot-Version: 4.2.0\n"
            "Spring-Boot-Classes: BOOT-INF/classes/\n"
            "Spring-Boot-Lib: BOOT-INF/lib/\n"
        ),
        root_entries=[("rev/r10/SubProp.class", sub, False)],
    )

    # Attributes that name packages rather than code.
    opens_mf = (
        "Manifest-Version: 1.0\n"
        "Main-Class: rev.r10.Opens\n"
        "Add-Opens: java.base/java.lang=ALL-UNNAMED\n"
        "Add-Exports: java.base/jdk.internal.misc=ALL-UNNAMED\n"
        "Enable-Native-Access: ALL-UNNAMED\n"
        "Automatic-Module-Name: rev.r10.opens\n"
    )
    add("opens.jar", tree_entries(classes / "opens"), opens_mf)

    # WAR layout.
    war_mf = (
        "Manifest-Version: 1.0\n"
        "Main-Class: org.springframework.boot.loader.launch.WarLauncher\n"
        "Start-Class: rev.r10.WarMain\n"
        "Spring-Boot-Version: 4.2.0\n"
        "Spring-Boot-Classes: WEB-INF/classes/\n"
        "Spring-Boot-Lib: WEB-INF/lib/\n"
    )
    add("war-lib.jar", tree_entries(classes / "war-lib"))
    add("war-prov.jar", tree_entries(classes / "war-prov"))
    war_entries = list(launch)
    war_entries += [("WEB-INF/classes/" + n, d, False) for n, d, _s in tree_entries(classes / "war-app")]
    war_entries.append(("WEB-INF/lib/war-lib.jar", (jars / "war-lib.jar").read_bytes(), True))
    war_entries.append(("WEB-INF/lib-provided/war-prov.jar", (jars / "war-prov.jar").read_bytes(), True))
    add("war.jar", war_entries, war_mf)

    # classpath.idx order against zip order, plus an absent line and an unlisted jar.
    for part, jarname in (("a", "idx-a.jar"), ("b", "idx-b.jar"), ("c", "idx-c.jar")):
        add(jarname, tree_entries(classes / ("idx-" + part)))
    idx_app = tree_entries(classes / "idx-app")
    # zip order a, c, b. Index order b, c, then a jar that is not there.
    # a is unlisted.
    idx_entries = list(launch)
    idx_entries += [("BOOT-INF/classes/" + n, d, False) for n, d, _s in idx_app]
    for part in ("a", "c", "b"):
        idx_entries.append(("BOOT-INF/lib/idx-%s.jar" % part, (jars / ("idx-%s.jar" % part)).read_bytes(), True))
    idx_entries.append((
        "BOOT-INF/classpath.idx",
        b'- "BOOT-INF/lib/idx-b.jar"\n- "BOOT-INF/lib/idx-c.jar"\n- "BOOT-INF/lib/missing.jar"\n',
        False,
    ))
    idx_entries.append((
        "BOOT-INF/layers.idx",
        b'- "BOOT-INF/lib/idx-c.jar"\n- "BOOT-INF/lib/idx-a.jar"\n- "BOOT-INF/lib/idx-b.jar"\n',
        False,
    ))
    add(
        "boot-idx.jar",
        idx_entries,
        BOOT.format(start="rev.r10.IdxUse") + "Spring-Boot-Classpath-Index: BOOT-INF/classpath.idx\n",
    )
    # No index: zip order a, c, b. The first body is a.
    noidx = list(launch)
    noidx += [("BOOT-INF/classes/" + n, d, False) for n, d, _s in idx_app]
    for part in ("a", "c", "b"):
        noidx.append(("BOOT-INF/lib/idx-%s.jar" % part, (jars / ("idx-%s.jar" % part)).read_bytes(), True))
    add("boot-noidx.jar", noidx, BOOT.format(start="rev.r10.IdxUse"))

    # Duplicate class entries inside BOOT-INF/classes. First has no forName.
    first_b = (classes / "bootdup-first/rev/r10/BootDup.class").read_bytes()
    last_b = (classes / "bootdup-last/rev/r10/BootDup.class").read_bytes()
    dup_entries = list(launch)
    dup_entries.append(("BOOT-INF/classes/rev/r10/BootDup.class", first_b, False))
    dup_entries.append(("BOOT-INF/classes/rev/r10/BootDup.class", first_b, False))
    dup_entries.append(("BOOT-INF/classes/rev/r10/BootDup.class", last_b, False))
    add("boot-dup.jar", dup_entries, BOOT.format(start="rev.r10.BootDup"))

    # Nested Class-Path. side.jar is NOT inside the boot jar.
    add("side.jar", tree_entries(classes / "side"))
    ncp_lib_entries = tree_entries(classes / "ncp-lib")
    add("ncp-lib.jar", ncp_lib_entries, "Manifest-Version: 1.0\nClass-Path: side.jar\n")
    boot(
        "boot-ncp.jar",
        "rev.r10.NcpMain",
        tree_entries(classes / "ncp-app"),
        [("ncp-lib.jar", jars / "ncp-lib.jar")],
    )
    # Outer manifest Class-Path, application calls Side directly.
    # A tiny class is compiled below if needed; NcpMain calls NcpRef, which
    # is inside the archive. This jar's manifest also names side.jar.
    boot(
        "boot-ncp-outer.jar",
        "rev.r10.NcpMain",
        tree_entries(classes / "ncp-app") + tree_entries(classes / "ncp-lib"),
        [],
        manifest=BOOT.format(start="rev.r10.NcpMain") + "Class-Path: side.jar\n",
    )

    # Versioned registration inside a boot archive.
    boot(
        "boot-verfact.jar",
        "rev.r10.ShowFact",
        tree_entries(classes / "showfact"),
        [("ver-reg.jar", jars / "ver-reg.jar")],
    )
    boot(
        "boot-verimp.jar",
        "rev.r10.ShowImp",
        tree_entries(classes / "showimp"),
        [("ver-reg.jar", jars / "ver-reg.jar")],
    )

    # Round 9 jars, rebuilt without the boot helper clobbering them.
    r9 = HIST / "r9"
    if (r9 / "mr-root").exists():
        add("r9-mr.jar", tree_entries(r9 / "mr-root"), MR)
        add("r9-appver.jar", tree_entries(r9 / "av-root"), MR)
        callmr = r9 / "app/rev/r9/CallMr.class"
        callav = r9 / "app/rev/r9/CallAppVer.class"
        if callmr.exists():
            boot(
                "r9-launchmr.jar",
                "rev.r9.CallMr",
                [("rev/r9/CallMr.class", callmr.read_bytes(), False)],
                [("mr.jar", jars / "r9-mr.jar")],
                manifest=BOOT.format(start="rev.r9.CallMr").replace("rev.r10", "rev.r9") if False else BOOT.format(start="rev.r9.CallMr"),
                index=["BOOT-INF/lib/mr.jar"],
            )
        if callav.exists():
            boot(
                "r9-appverboot.jar",
                "rev.r9.CallAppVer",
                [("rev/r9/CallAppVer.class", callav.read_bytes(), False)],
                [("appver.jar", jars / "r9-appver.jar")],
            )
    craft = HIST / "craft"
    for name in ("dup-benign-first.jar", "dup-danger-first.jar"):
        srcp = craft / name
        if srcp.exists():
            shutil.copy(srcp, jars / ("r9-" + name))
            built["r9-" + name] = jars / ("r9-" + name)
    print("packaged", len(built))
    return built


def run(cmd, timeout=90, cwd=None):
    try:
        p = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout, cwd=cwd)
        out = (p.stdout or "") + (p.stderr or "")
        return p.returncode, out
    except subprocess.TimeoutExpired as e:
        out = (e.stdout or "") + (e.stderr or "")
        if isinstance(out, bytes):
            out = out.decode(errors="replace")
        return 124, out + "\nTIMEOUT\n"


def witness(dest, built, lib):
    jars = dest / "jars"
    lines = []

    def rec(title, cmd, timeout=90, cwd=None):
        code, out = run(cmd, timeout=timeout, cwd=cwd)
        lines.append("## " + title + " (" + str(code) + ")")
        lines.append(out.rstrip())
        lines.append("")
        print("witness", title, code)

    spring = ":".join(str(lib[n]) for n in (
        "spring-context-7.1.0.jar", "spring-beans-7.1.0.jar", "spring-core-7.1.0.jar",
        "spring-expression-7.1.0.jar", "spring-aop-7.1.0.jar", "spring-boot-4.2.0.jar",
        "spring-boot-autoconfigure-4.2.0.jar",
    ))
    logs = ":".join(str(lib[n]) for n in ("logback-classic-1.6.6.jar", "logback-core-1.6.6.jar", "slf4j-api-2.0.20.jar"))
    core = str(lib["spring-core-7.1.0.jar"])
    beans = str(lib["spring-beans-7.1.0.jar"])
    drive = str(dest / "classes/drive")
    loop = str(dest / "classes/loop")

    def cp(*parts):
        return ":".join(str(p) for p in parts)

    # Variants.
    for name, jar in (
        ("kind", "kind.jar"),
        ("parent", "parent.jar"),
        ("loader", "loader.jar"),
    ):
        main = {"kind": "rev.r10.CallKind", "parent": "rev.r10.CallParent", "loader": "rev.r10.CallLoader"}[name]
        rec(name, [JAVA, "-cp", cp(jars / jar, spring), main])
    rec("split-21", [JAVA, "-cp", cp(jars / "split-app.jar", jars / "split-early.jar", jars / "split-late.jar"), "rev.r10.CallSplit"])
    rec("split-25", [str(JDK25), "-cp", cp(jars / "split-app.jar", jars / "split-early.jar", jars / "split-late.jar"), "rev.r10.CallSplit"])
    rec("twover", [JAVA, "-cp", str(jars / "twover.jar"), "rev.r10.CallTwo"])
    rec("shadow", [JAVA, "-cp", cp(jars / "shadow-app.jar", jars / "shadow-early.jar", jars / "shadow-late.jar"), "rev.r10.CallShadow"])
    for name in ("mr-std.jar", "mr-case.jar", "mr-cont.jar", "mr-tab.jar", "mr-perentry.jar", "mr-bom.jar"):
        rec(name, [JAVA, "-cp", str(jars / name), "rev.r10.CallMr"])
    rec(
        "oddver",
        [JAVA, "-cp", cp(drive, jars / "oddver.jar"), "Drive", "rev.r10.MrBody", "rev.r10.TooOld", "rev.r10.NotNum", "rev.r10.PadNine"],
    )
    rec("plain-cp", [JAVA, "-cp", str(jars / "plain.jar"), "rev.r10.PlainApp"])
    rec("plain-jar", [JAVA, "-jar", str(jars / "plain.jar")])

    # Closure.
    keep_cp = cp(jars / "keep-app.jar", jars / "keep-lib.jar", spring)
    for main in ("rev.r10.ConcatFold", "rev.r10.ConcatLive", "rev.r10.AnnoHold", "rev.r10.ConstHold", "rev.r10.CharArr", "rev.r10.ByteArr", "rev.r10.OnName"):
        rec(main, [JAVA, "-cp", keep_cp, main])
    rec("nat", [JAVA, "-cp", cp(jars / "nat-app.jar", jars / "byname.jar"), "rev.r10.KeepByName"])
    rec("natnest", [JAVA, "-cp", str(jars / "nat-app.jar"), "rev.r10.NatNest"])
    rec("foreign", [JAVA, "--enable-preview", "-cp", str(jars / "nat-app.jar"), "rev.r10.Foreign"])
    rec("procs", [JAVA, "-cp", str(jars / "nat-app.jar"), "rev.r10.Procs"])
    rec("tri", [JAVA, "-cp", str(jars / "tri.jar"), "rev.r10.Tri"])

    # Crafted constant-pool classes.
    craft = str(dest / "craft")
    rec("condy-oob", [JAVA, "-cp", craft, "rev.r10.CondyOob"])
    rec("condy-self", [JAVA, "-cp", craft, "rev.r10.CondySelf"])
    rec("condy-loop", [JAVA, "-cp", cp(loop, craft), "Loop", "rev.r10.CondySelf", "loop"])
    rec("handles", [JAVA, "-cp", craft, "rev.r10.Handles10"])
    rec("fieldh", [JAVA, "-cp", cp(craft, core), "rev.r10.FieldH"])
    rec("modpack", [JAVA, "-cp", craft, "rev.r10.ModPack"])
    rec("modpack-25", [str(JDK25), "-cp", craft, "rev.r10.ModPack"])
    rec("badop", [JAVA, "-cp", cp(loop, craft), "Loop", "rev.r10.BadOp", "ok"])
    rec("badop-bad", [JAVA, "-cp", cp(loop, craft), "Loop", "rev.r10.BadOp", "bad"])
    rec("major65", [JAVA, "--enable-preview", "-cp", craft, "rev.r10.Major65p"])
    rec("major69", [JAVA, "-cp", craft, "rev.r10.Major69"])
    rec("major69-25", [str(JDK25), "-cp", craft, "rev.r10.Major69"])
    rec("major69p-25", [str(JDK25), "--enable-preview", "-cp", craft, "rev.r10.Major69p"])

    # Registration.
    reg_cp = cp(jars / "showfact.jar", jars / "ver-reg.jar", core, beans)
    rec("verfact", [JAVA, "-cp", reg_cp, "rev.r10.ShowFact"])
    rec("verimp", [JAVA, "-cp", cp(jars / "showimp.jar", jars / "ver-reg.jar", spring), "rev.r10.ShowImp"])
    rec("fact-dup-app", [JAVA, "-cp", cp(jars / "fact-dup-app.jar", jars / "reg-classes.jar", core), "rev.r10.ShowFact"])
    rec("fact-dup-dep", [JAVA, "-cp", cp(jars / "showfact.jar", jars / "fact-dup-dep.jar", core), "rev.r10.ShowFact"])
    rec("svc", [JAVA, "-verbose:class", "-cp", cp(jars / "svc.jar", jars / "ver-reg.jar"), "rev.r10.SvcUse"])

    # Data.
    rec("xml", [JAVA, "-cp", cp(jars / "xml-app.jar", jars / "xml-hid.jar", spring), "rev.r10.XmlMain"])
    rec("log", [JAVA, "-cp", cp(jars / "log-app.jar", jars / "log-hid.jar", logs), "rev.r10.LogMain"])
    rec("prop", [JAVA, "-cp", cp(jars / "prop-app.jar", jars / "prop-hid.jar", spring, str(lib["snakeyaml-2.7.jar"])), "rev.r10.PropApp"], timeout=120)

    # Launch.
    side_dir = str(jars)
    rec("mylaunch", [JAVA, "-jar", str(jars / "boot-mylaunch.jar")])
    rec("subprop", [JAVA, "-jar", str(jars / "boot-subprop.jar")], timeout=40)
    rec("startlib", [JAVA, "-jar", str(jars / "boot-start.jar")])
    rec("opens-jar", [JAVA, "-jar", str(jars / "opens.jar")])
    rec("opens-flag", [JAVA, "--add-opens", "java.base/java.lang=ALL-UNNAMED", "-cp", str(jars / "opens.jar"), "rev.r10.Opens"])
    rec("war", [JAVA, "-jar", str(jars / "war.jar")])
    rec("idx", [JAVA, "-jar", str(jars / "boot-idx.jar")])
    rec("noidx", [JAVA, "-jar", str(jars / "boot-noidx.jar")])
    rec("bootdup", [JAVA, "-jar", str(jars / "boot-dup.jar")])
    rec("ncp-nested", [JAVA, "-jar", str(jars / "boot-ncp.jar")], cwd=side_dir)
    rec("ncp-outer", [JAVA, "-jar", str(jars / "boot-ncp-outer.jar")], cwd=side_dir)
    rec("host-jar", [JAVA, "-jar", str(jars / "host.jar")], cwd=side_dir)
    rec("host-cp", [JAVA, "-cp", str(jars / "host.jar"), "rev.r10.Host"], cwd=side_dir)
    rec("boot-verfact", [JAVA, "-jar", str(jars / "boot-verfact.jar")])
    rec("boot-verimp", [JAVA, "-jar", str(jars / "boot-verimp.jar")])

    # Round 9, on the jars this driver rebuilt.
    if "r9-launchmr.jar" in built:
        rec("r9-launchmr", [JAVA, "-jar", str(jars / "r9-launchmr.jar")])
    if "r9-appverboot.jar" in built:
        rec("r9-appverboot", [JAVA, "-jar", str(jars / "r9-appverboot.jar")])
    if "r9-mr.jar" in built:
        app = str(HIST / "r9/app")
        rec("r9-mr-cp", [JAVA, "-cp", cp(app, jars / "r9-mr.jar"), "rev.r9.CallMr"])
        rec("r9-which", [JAVA, "-cp", str(HIST / "r9/tools"), "Which", str(jars / "r9-mr.jar"), "rev/r9/Payload.class", "rev/r9/VersionOnly.class", "rev/r9/Older.class", "rev/r9/FutureOnly.class"])
    craft_dir = str(HIST / "craft")
    if Path(craft_dir, "rev/r9/Run.class").exists():
        rec("r9-run", [JAVA, "-cp", cp(craft_dir, HIST / "r9/lib", beans, core), "rev.r9.Run"])
    for name in ("r9-dup-benign-first.jar", "r9-dup-danger-first.jar"):
        if name in built:
            rec(name, [JAVA, "-cp", cp(HIST / "r9/tools"), "Which", str(jars / name), "rev/r9/Same.class"])

    text = "\n".join(lines)
    (dest / "witness.txt").write_text(text)
    print("witness bytes", len(text))


def sweep_all(reports, built):
    craft = built["tri.jar"].parent.parent / "craft"
    # tri.jar's parent is jars/, parent.parent is dest. craft is dest/craft.
    dest = built["tri.jar"].parent.parent
    jobs = [
        ("kind", ["kind.jar"]),
        ("parent", ["parent.jar"]),
        ("loader", ["loader.jar"]),
        ("split", ["split-app.jar", "split-early.jar", "split-late.jar"]),
        ("twover", ["twover.jar"]),
        ("shadow", ["shadow-app.jar", "shadow-early.jar", "shadow-late.jar"]),
        ("mr-std", ["mr-std.jar"]),
        ("mr-case", ["mr-case.jar"]),
        ("mr-cont", ["mr-cont.jar"]),
        ("mr-tab", ["mr-tab.jar"]),
        ("mr-perentry", ["mr-perentry.jar"]),
        ("mr-bom", ["mr-bom.jar"]),
        ("oddver", ["oddver.jar"]),
        ("plain", ["plain.jar"]),
        ("keep", ["keep-app.jar", "keep-lib.jar"]),
        ("nat", ["nat-app.jar", "byname.jar"]),
        ("tri", ["tri.jar"]),
        ("craft", []),  # directory
        ("verbad", ["craft-verbad.jar"]),
        ("bad", ["craft-bad.jar"]),
        ("fact-dup-app", ["fact-dup-app.jar", "reg-classes.jar"]),
        ("fact-dup-dep", ["showfact.jar", "fact-dup-dep.jar"]),
        ("verfact", ["showfact.jar", "ver-reg.jar"]),
        ("verimp", ["showimp.jar", "ver-reg.jar"]),
        ("svc", ["svc.jar", "ver-reg.jar"]),
        ("xml", ["xml-app.jar", "xml-hid.jar"]),
        ("log", ["log-app.jar", "log-hid.jar"]),
        ("prop", ["prop-app.jar", "prop-hid.jar"]),
        ("host", ["host.jar"]),
        ("mylaunch", ["boot-mylaunch.jar"]),
        ("subprop", ["boot-subprop.jar"]),
        ("start", ["boot-start.jar"]),
        ("opens", ["opens.jar"]),
        ("war", ["war.jar"]),
        ("idx", ["boot-idx.jar"]),
        ("noidx", ["boot-noidx.jar"]),
        ("bootdup", ["boot-dup.jar"]),
        ("ncp", ["boot-ncp.jar"]),
        ("ncp-outer", ["boot-ncp-outer.jar"]),
        ("boot-verfact", ["boot-verfact.jar"]),
        ("boot-verimp", ["boot-verimp.jar"]),
    ]
    if "r9-launchmr.jar" in built:
        jobs.append(("r9-launchmr", ["r9-launchmr.jar"]))
    if "r9-appverboot.jar" in built:
        jobs.append(("r9-appver", ["r9-appverboot.jar"]))
    if "r9-dup-benign-first.jar" in built:
        jobs.append(("r9-same-benign", ["r9-dup-benign-first.jar"]))
        jobs.append(("r9-same-danger", ["r9-dup-danger-first.jar"]))
    r9craft = HIST / "craft"
    if r9craft.exists():
        jobs.append(("r9-craft", []))

    jars = dest / "jars"
    for name, args in jobs:
        out = reports / (name + ".json")
        if name == "craft":
            cmd = [str(JAGO), "sweep", "-o", str(out), str(dest / "craft")]
        elif name == "r9-craft":
            cmd = [str(JAGO), "sweep", "-o", str(out), str(r9craft), str(SP / "BOOT-INF/lib/spring-beans-7.1.0.jar"), str(SP / "BOOT-INF/lib/spring-core-7.1.0.jar")]
        else:
            cmd = [str(JAGO), "sweep", "-o", str(out)] + [str(jars / a) for a in args]
        r = subprocess.run(cmd, capture_output=True, text=True)
        print("sweep", name, r.returncode)
        if r.returncode != 0:
            (reports / (name + ".err")).write_text(r.stdout + r.stderr)

    # Determinism on one jar, from three directories.
    kind = str(jars / "kind.jar")
    paths = []
    for label, cwd in (("repo", REPO), ("tmp", Path("/tmp")), ("scratch", dest)):
        out = reports / ("det-kind-" + label + ".json")
        subprocess.run([str(JAGO), "sweep", "-o", str(out), kind], cwd=cwd, check=True)
        paths.append(out)
    same = paths[0].read_bytes() == paths[1].read_bytes() == paths[2].read_bytes()
    print("DET kind", "match" if same else "DIFFER")


def digest(reports, path):
    import json
    lines = []
    keys = (
        "rev/r10", "rev/r9", "forName", "native", "Class-Path", "launcher",
        "BeanDefinition", "Hidden", "Same", "Payload", "VersionOnly", "Older",
        "AppVer", "FutureOnly", "constant-dynamic", "ProcessBuilder", "loadLibrary",
        "foreign", "exec", "unparsed", "extends java",
    )
    for jf in sorted(reports.glob("*.json")):
        if jf.name.startswith("det-"):
            continue
        try:
            rep = json.loads(jf.read_text())
        except Exception as e:
            lines.append("## " + jf.name + " UNREADABLE " + str(e))
            continue
        lines.append("## " + jf.name)
        lines.append("summary " + json.dumps(rep.get("summary"), sort_keys=True))
        for section in ("primitives", "seam_members", "jdk_members"):
            for row in rep.get(section) or []:
                blob = json.dumps(row, sort_keys=True)
                if any(k in blob for k in keys):
                    w = row.get("where") or {}
                    lines.append(
                        "%s %s %s L%s %s | %s | %s"
                        % (
                            section[:4],
                            w.get("class", ""),
                            w.get("member", ""),
                            w.get("line", ""),
                            w.get("variant", ""),
                            row.get("primitive") or row.get("member"),
                            row.get("status"),
                        )
                    )
        for row in rep.get("seam_types") or []:
            blob = json.dumps(row)
            if "rev/r10" in blob or "springframework" in blob or "BeanDefinition" in blob:
                if "rev/r10" in blob or "BeanDefinition" in blob or "ApplicationContext" in blob or "Component" in blob or "ClassLoader" in blob or "Ordered" in blob:
                    lines.append("SEAM " + row.get("type", "") + " " + row.get("status", "") + " by " + ",".join(row.get("referenced_by") or []))
        for row in rep.get("participants") or []:
            lines.append("PART " + json.dumps(row, sort_keys=True))
        miss = rep.get("missing_classes") or []
        if miss:
            lines.append("MISSING " + " ".join(miss))
        skipped = rep.get("unparsed_class_files") or rep.get("skipped") or []
        # The report field is confirmed below if empty.
        for key in ("unparsed_class_files", "skipped", "unparsed"):
            if rep.get(key):
                for row in rep[key]:
                    lines.append("SKIP " + key + " " + str(row)[:300])
        kept = rep.get("kept_library_classes") or []
        interesting = [k for k in kept if "rev/" in k]
        if interesting:
            lines.append("KEPT " + " ".join(interesting))
        lines.append("")
    # Show the report's keys once.
    sample = next(reports.glob("kind.json"), None)
    if sample:
        rep = json.loads(sample.read_text())
        lines.insert(0, "KEYS " + " ".join(sorted(rep.keys())))
    path.write_text("\n".join(lines))
    print("digest", path, "lines", len(lines))


if __name__ == "__main__":
    main()
