#!/usr/bin/env python3
"""Round 11 review driver.

Builds the round-11 seeds, replays the four round-10 defect jars, runs
them on a JVM, and sweeps them with the pinned jago binary. Jars and
reports go to the scratch directory. Nothing here is part of the module
build.

Usage: pack.py [scratch-dir]
"""

import os
import re
import shutil
import subprocess
import sys
import zipfile
from pathlib import Path

REPO = Path("/Users/marcelo/work/github.com/marcelocantos/jago")
SRC10 = REPO / "docs/reviews/T4-round10/src"
PET = Path("/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar")
JDK25 = Path("/Volumes/Storage/worktrees/jago-jdk25/jdk/Contents/Home/bin/java")
ROOT = Path(subprocess.check_output(["scratch-root"], text=True).strip())
# The review binaries were built under the Storage worktree root.
# scratch-root's probe times out when the machine is loaded and then
# prints the internal-disk fallback, which does not hold the binaries.
PIN = Path("/Volumes/Storage/worktrees")
if not (PIN / "jago-review-t4r11-bin/jago").is_file():
    PIN = ROOT
JAGO = PIN / "jago-review-t4r11-bin/jago"
PARENT = PIN / "jago-review-t4r11-old-bin/jago"
LOADER = PIN / "jago-review-t4r11-libs/loader"

JAVA_HOME = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip())
JAVAC = str(JAVA_HOME / "bin/javac")
JAVA = str(JAVA_HOME / "bin/java")
JAVAP = str(JAVA_HOME / "bin/javap")

MR = "Manifest-Version: 1.0\nMulti-Release: true\n"
BOOT = (
    "Manifest-Version: 1.0\n"
    "Main-Class: org.springframework.boot.loader.launch.JarLauncher\n"
    "Start-Class: {start}\n"
    "Spring-Boot-Version: 4.2.0\n"
    "Spring-Boot-Classes: BOOT-INF/classes/\n"
    "Spring-Boot-Lib: BOOT-INF/lib/\n"
)
WAR = (
    "Manifest-Version: 1.0\n"
    "Main-Class: org.springframework.boot.loader.launch.WarLauncher\n"
    "Start-Class: {start}\n"
    "Spring-Boot-Version: 4.2.0\n"
    "Spring-Boot-Classes: WEB-INF/classes/\n"
    "Spring-Boot-Lib: WEB-INF/lib/\n"
)

STRAIGHT = [
    "java.lang.Object", "java.lang.String", "java.lang.Integer", "java.lang.Long",
    "java.lang.Double", "java.lang.Float", "java.lang.Short", "java.lang.Byte",
    "java.lang.Boolean", "java.lang.Character", "java.lang.Void", "java.lang.Thread",
    "java.lang.System", "java.lang.Math", "java.lang.Enum", "java.lang.Number",
    "java.lang.Throwable", "java.lang.Exception", "java.lang.RuntimeException", "java.lang.Error",
    "java.lang.StringBuilder", "java.lang.StringBuffer", "java.lang.Process", "java.lang.Runtime",
    "java.lang.ThreadGroup", "java.lang.StackTraceElement", "java.lang.Module", "java.lang.ClassLoader",
    "java.lang.Package", "java.lang.StrictMath", "java.lang.Compiler", "java.lang.InheritableThreadLocal",
    "java.lang.ThreadLocal", "java.lang.ref.Reference", "java.util.ArrayList", "java.util.HashMap",
    "java.util.Locale", "java.util.Date", "java.util.Calendar", "java.util.UUID",
]


def main():
    dest = Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT / "jago-review-t4r11-seeds"
    # T4_RESUME=1 keeps a dest whose compile died after the early
    # javacs. A class file is skipped only when it is already there.
    resume = os.environ.get("T4_RESUME") == "1" and dest.exists()
    if dest.exists() and not resume:
        shutil.rmtree(dest)
    classes = dest / "classes"
    jars = dest / "jars"
    reports = dest / "reports"
    for p in (classes, jars, reports):
        p.mkdir(parents=True, exist_ok=True)
    lib = extract_libs(dest / "lib")
    write_sources(dest / "src")
    compile_all(dest, classes, lib)
    built = package(dest, classes, jars)
    witness(dest, built, lib)
    sweep_all(reports, built)
    check(reports, dest)
    audit_static(reports / "app.json", classes, dest / "static-audit.txt")
    print("PACK DONE", dest)


def extract_libs(lib):
    lib.mkdir(parents=True, exist_ok=True)
    want = {
        "spring-core-7.1.0.jar",
        "spring-beans-7.1.0.jar",
        "spring-context-7.1.0.jar",
        "spring-expression-7.1.0.jar",
        "spring-aop-7.1.0.jar",
        "spring-boot-4.2.0.jar",
        "spring-data-commons-4.2.0.jar",
    }
    found = {}
    with zipfile.ZipFile(PET) as z:
        for name in z.namelist():
            base = os.path.basename(name)
            if base in want and base not in found:
                target = lib / base
                target.write_bytes(z.read(name))
                found[base] = target
    missing = want - set(found)
    if missing:
        sys.exit("missing jars: " + " ".join(sorted(missing)))
    return found


def _compiled(dest, source):
    text = source.read_text(errors="replace")
    package = re.search(r"package\s+([\w.]+)\s*;", text)
    kind = re.search(r"\b(?:class|interface|enum)\s+(\w+)", text)
    if not kind:
        return False
    rel = package.group(1).replace(".", "/") + "/" if package else ""
    return (dest / (rel + kind.group(1) + ".class")).is_file()


def javac(dest, sources, classpath="", exports=False):
    dest.mkdir(parents=True, exist_ok=True)
    if os.environ.get("T4_RESUME") == "1" and sources and all(_compiled(dest, s) for s in sources):
        print("resume skip", dest)
        return
    # --release refuses --add-exports of a system module, which the
    # jdk.internal.misc.Unsafe call needs. -source/-target stay on 21.
    cmd = [JAVAC, "-g", "-d", str(dest)]
    if exports:
        cmd[1:1] = ["-source", "21", "-target", "21", "--add-exports=java.base/jdk.internal.misc=ALL-UNNAMED"]
    else:
        cmd[1:1] = ["--release", "21"]
    if classpath:
        cmd += ["-cp", classpath]
    cmd += [str(s) for s in sources]
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode != 0:
        sys.stderr.write(r.stdout + r.stderr)
        sys.exit("javac failed for " + str(sources[0]))


def sources_under(*parts):
    root = SRC10.joinpath(*parts)
    return sorted(root.rglob("*.java"))


def compile_all(dest, classes, lib):
    spring = ":".join(str(lib[n]) for n in (
        "spring-context-7.1.0.jar", "spring-beans-7.1.0.jar", "spring-core-7.1.0.jar",
        "spring-expression-7.1.0.jar", "spring-aop-7.1.0.jar", "spring-boot-4.2.0.jar",
        "spring-data-commons-4.2.0.jar",
    ))
    src = dest / "src"
    javac(classes / "lib", [src / "Lib.java", src / "Marker.java", src / "DepSvc.java"])
    javac(classes / "libspring", [src / "LibSpring.java"], spring + ":" + str(classes / "lib"))
    javac(classes / "v21", [src / "V21.java"], spring + ":" + str(classes / "lib"))
    javac(classes / "hid", [src / "Hid.java"])
    javac(classes / "right", [src / "Right.java"])
    for variant in ("extra", "sub", "deep", "marker", "dupfirst", "duplast", "verbase", "ver21", "onlyboot", "warbase", "war21"):
        files = list((src / "boot" / variant).glob("*.java"))
        if files:
            javac(classes / "boot" / variant, files)
    boot_cp = ":".join(str(classes / "boot" / v) for v in ("verbase", "warbase", "extra", "sub", "deep"))
    javac(classes / "boot", list((src / "boot").glob("*.java")), boot_cp)
    app_cp = spring + ":" + str(classes / "lib") + ":" + str(classes / "libspring")
    javac(classes / "app", [src / "App.java", src / "Prims.java", src / "Paths.java", src / "Straight.java", src / "Body.java"], app_cp, exports=True)

    # Round 10 defect sources.
    javac(classes / "split-base", sources_under("split", "base"))
    javac(classes / "split-v17", sources_under("split", "v17"))
    javac(classes / "split-v21", sources_under("split", "v21"))
    javac(classes / "split-v25", sources_under("split", "v25"))
    javac(classes / "old", sources_under("old"))
    javac(classes / "idx-a", sources_under("idx", "a"))
    javac(classes / "idx-b", sources_under("idx", "b"))
    javac(classes / "idx-c", sources_under("idx", "c"))
    javac(classes / "idx-app", sources_under("idx", "app"), str(classes / "idx-a"))
    javac(classes / "r10lib", sources_under("lib"))
    javac(classes / "kind-base", sources_under("kind", "base"))
    javac(classes / "kind-v21", sources_under("kind", "v21"), spring + ":" + str(classes / "r10lib"))
    javac(classes / "parent-base", sources_under("parent", "base"))
    javac(classes / "parent-v21", sources_under("parent", "v21"), spring)
    javac(classes / "loader-base", sources_under("loader", "base"))
    javac(classes / "loader-v21", sources_under("loader", "v21"))
    body = ":".join(str(classes / g) for g in (
        "kind-base", "kind-v21", "parent-base", "parent-v21",
        "loader-base", "loader-v21", "split-base", "split-v21", "r10lib",
    ))
    # The round-10 app tree also contains callers for jars this replay
    # does not build (CallMr, CallShadow, CallTwo). Compile the four
    # callers the witness runs.
    callers = [SRC10 / "app/rev/r10" / n for n in (
        "CallKind.java", "CallLoader.java", "CallParent.java", "CallSplit.java",
    )]
    javac(classes / "r10app", callers, spring + ":" + body)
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
    print("compiled")


def tree_entries(root, prefix=""):
    out = []
    if not root.exists():
        return out
    for p in sorted(root.rglob("*")):
        if p.is_file():
            out.append((prefix + p.relative_to(root).as_posix(), p.read_bytes(), False))
    return out


def write_zip(path, entries, manifest=None):
    path.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(path, "w") as z:
        if manifest is not None:
            if isinstance(manifest, str):
                manifest = manifest.encode()
            if not manifest.endswith(b"\n"):
                manifest += b"\n"
            info = zipfile.ZipInfo("META-INF/MANIFEST.MF")
            info.compress_type = zipfile.ZIP_DEFLATED
            z.writestr(info, manifest)
        for name, data, stored in entries:
            info = zipfile.ZipInfo(name)
            info.compress_type = zipfile.ZIP_STORED if stored else zipfile.ZIP_DEFLATED
            z.writestr(info, data)


def launcher_entries():
    out = []
    for p in sorted(LOADER.rglob("*.class")):
        out.append((p.relative_to(LOADER).as_posix(), p.read_bytes(), False))
    if not out:
        sys.exit("no launcher classes under " + str(LOADER))
    return out


def class_files(root):
    return [(p.relative_to(root).as_posix(), p.read_bytes()) for p in sorted(root.rglob("*.class"))]


def package(dest, classes, jars):
    built = {}

    def add(name, entries, manifest=None):
        path = jars / name
        write_zip(path, entries, manifest)
        built[name] = path
        return path

    def versioned(group, ver):
        return [("META-INF/versions/%s/%s" % (ver, n), d, False) for n, d in class_files(classes / group)]

    lib_factories = (
        "# comment\n"
        "org.springframework.context.ApplicationContextInitializer=rev.r11.lib.DepLib,\\\n"
        "rev.r11.lib.OnlyFact,rev.r11.lib.NoSuch\n"
    ).encode()
    components = (
        "# comment\n"
        "rev.r11.lib.DepComp=org.springframework.stereotype.Component\n"
        "rev.r11.lib.DepComp=org.springframework.stereotype.Component\n"
        "rev.r11.lib.NoComp=org.springframework.stereotype.Component\n"
    ).encode()
    lib_entries = tree_entries(classes / "lib") + tree_entries(classes / "libspring")
    lib_entries += [("META-INF/versions/21/" + n, d, False) for n, d, _s in tree_entries(classes / "v21")]
    lib_entries.append(("META-INF/spring.factories", lib_factories, False))
    lib_entries.append(("META-INF/spring.components", components, False))
    add("lib.jar", lib_entries, MR)

    app_factories = (
        b"# comment\r\n"
        b"org.springframework.context.ApplicationContextInitializer="
        b"rev.r11.lib.DepLf,\\\r\n"
        b"rev.r11.lib.DepCrlf\r\n"
    )
    imports = (
        "# comment\n"
        "rev.r11.lib.DepImp\n"
        "rev.r11.lib.DepImp\n"
        "rev.r11.lib.MissingImp\n"
    ).encode()
    services = b"# comment\nrev.r11.lib.DepSvc\nrev.r11.lib.DepSvc\n"
    beans = b'<beans><bean class="rev.r11.lib.XmlHid"/></beans>\n'
    hid = (classes / "hid/rev/r11/lib/Hid.class").read_bytes()
    right = (classes / "right/rev/r11/lib/Right.class").read_bytes()
    app_entries = tree_entries(classes / "app")
    app_entries.append(("META-INF/spring.factories", app_factories, False))
    app_entries.append(("META-INF/spring/org.springframework.context.ApplicationContextInitializer.imports", imports, False))
    app_entries.append(("META-INF/services/rev.r11.lib.Marker", services, False))
    app_entries.append(("beans.xml", beans, False))
    app_entries.append(("rev/r11/lib/Hid.clazz", hid, False))
    app_entries.append(("wrong/path/X.class", right, False))
    add("app.jar", app_entries, "Manifest-Version: 1.0\nMain-Class: rev.r11.lib.App\n")

    # Round 10 jars.
    early = versioned("split-v25", "25")
    add("split-early.jar", [(n, d, s) for n, d, s in early], MR)
    late = [(n, d, False) for n, d in class_files(classes / "split-base")]
    late += versioned("split-v21", "21")
    late += versioned("split-v17", "17")
    add("split-late.jar", late, MR)
    add("split-app.jar", [(n, d, False) for n, d in class_files(classes / "r10app") if n.endswith("CallSplit.class")])

    odd = []
    odd.append(("META-INF/versions/8/rev/r10/TooOld.class", (classes / "old/rev/r10/TooOld.class").read_bytes(), False))
    odd.append(("META-INF/versions/abc/rev/r10/NotNum.class", (classes / "old/rev/r10/NotNum.class").read_bytes(), False))
    odd.append(("META-INF/versions/09/rev/r10/PadNine.class", (classes / "old/rev/r10/PadNine.class").read_bytes(), False))
    add("oddver.jar", odd, MR)

    def mr_app(name, base, ver, callers):
        entries = [(n, d, False) for n, d in class_files(classes / base)]
        entries += versioned(ver, "21")
        for c in callers:
            entries.append((c, (classes / "r10app" / c).read_bytes(), False))
        add(name, entries, MR)

    # FromVar stays unversioned, beside the versioned Kind.
    kind_entries = [(n, d, False) for n, d in class_files(classes / "kind-base")]
    kind_entries += versioned("kind-v21", "21")
    kind_entries += [(n, d, False) for n, d in class_files(classes / "r10lib")]
    kind_entries.append(("rev/r10/CallKind.class", (classes / "r10app/rev/r10/CallKind.class").read_bytes(), False))
    add("kind.jar", kind_entries, MR)
    mr_app("parent.jar", "parent-base", "parent-v21", ["rev/r10/CallParent.class"])
    mr_app("loader.jar", "loader-base", "loader-v21", ["rev/r10/CallLoader.class"])

    for part in ("a", "b", "c"):
        add("idx-%s.jar" % part, [(n, d, False) for n, d in class_files(classes / ("idx-" + part))])

    def boot(name, start, class_root, nested, extra=None, index=None, war=False):
        entries = launcher_entries()
        prefix = "WEB-INF/classes/" if war else "BOOT-INF/classes/"
        libpre = "WEB-INF/lib/" if war else "BOOT-INF/lib/"
        for n, d in class_files(class_root) if isinstance(class_root, Path) else class_root:
            entries.append((prefix + n, d, False))
        for jarname, blob in nested:
            entries.append((libpre + jarname, blob, True))
        if extra:
            entries.extend(extra)
        mf = (WAR if war else BOOT).format(start=start)
        if index is not None:
            body = "".join('- "%s"\n' % line for line in index)
            entries.append(("BOOT-INF/classpath.idx", body.encode(), False))
            mf += "Spring-Boot-Classpath-Index: BOOT-INF/classpath.idx\n"
        add(name, entries, mf)

    idx_classes = class_files(classes / "idx-app")
    nested = [( "idx-%s.jar" % p, (jars / ("idx-%s.jar" % p)).read_bytes()) for p in ("a", "c", "b")]
    boot(
        "boot-idx.jar",
        "rev.r10.IdxUse",
        idx_classes,
        nested,
        index=["BOOT-INF/lib/idx-b.jar", "BOOT-INF/lib/idx-c.jar", "BOOT-INF/lib/missing.jar"],
    )

    def plain_jar(name, class_root):
        return add(name, [(n, d, False) for n, d in class_files(class_root)])

    plain_jar("extra.jar", classes / "boot/extra")
    plain_jar("sub.jar", classes / "boot/sub")
    plain_jar("deep.jar", classes / "boot/deep")
    # A boot-shaped jar nested inside the outer boot jar. Its own
    # BOOT-INF/lib is the second level.
    inner_entries = [("BOOT-INF/lib/deep.jar", (jars / "deep.jar").read_bytes(), True)]
    inner_entries.append(("BOOT-INF/classes/rev/r11/boot/Inner.class", (classes / "boot/marker/rev/r11/boot/Inner.class").read_bytes(), False))
    add("inner-boot.jar", inner_entries, "Manifest-Version: 1.0\n")

    def one(name):
        return (classes / "boot" / name).read_bytes() if False else None

    def boot_classes(*names):
        out = []
        for n in names:
            rel = "rev/r11/boot/" + n + ".class"
            out.append((rel, (classes / "boot" / rel).read_bytes()))
        return out

    boot("boot-extra-idx.jar", "rev.r11.boot.ExtraMain", boot_classes("ExtraMain"), [],
         extra=[("BOOT-INF/extra/extra.jar", (jars / "extra.jar").read_bytes(), True)],
         index=["BOOT-INF/extra/extra.jar"])
    boot("boot-extra-noidx.jar", "rev.r11.boot.ExtraMain", boot_classes("ExtraMain"), [],
         extra=[("BOOT-INF/extra/extra.jar", (jars / "extra.jar").read_bytes(), True)])
    boot("boot-sub-idx.jar", "rev.r11.boot.SubMain", boot_classes("SubMain"),
         [("nested/sub.jar", (jars / "sub.jar").read_bytes())],
         index=["BOOT-INF/lib/nested/sub.jar"])
    boot("boot-sub-noidx.jar", "rev.r11.boot.SubMain", boot_classes("SubMain"),
         [("nested/sub.jar", (jars / "sub.jar").read_bytes())])
    boot("boot-deep.jar", "rev.r11.boot.DeepMain", boot_classes("DeepMain"),
         [("inner-boot.jar", (jars / "inner-boot.jar").read_bytes())])

    first = (classes / "boot/dupfirst/rev/r11/boot/BootDup.class").read_bytes()
    last = (classes / "boot/duplast/rev/r11/boot/BootDup.class").read_bytes()
    dup = launcher_entries()
    dup.append(("BOOT-INF/classes/rev/r11/boot/BootDup.class", first, False))
    dup.append(("BOOT-INF/classes/rev/r11/boot/BootDup.class", last, False))
    add("boot-dup.jar", dup, BOOT.format(start="rev.r11.boot.BootDup"))

    base_body = (classes / "boot/verbase/rev/r11/boot/BootBody.class").read_bytes()
    ver_body = (classes / "boot/ver21/rev/r11/boot/BootBody.class").read_bytes()
    only_boot = (classes / "boot/onlyboot/rev/r11/boot/OnlyBoot.class").read_bytes()
    ver_entries = launcher_entries()
    ver_entries.append(("BOOT-INF/classes/rev/r11/boot/BootBody.class", base_body, False))
    ver_entries.append(("BOOT-INF/classes/rev/r11/boot/VerMain.class", (classes / "boot/rev/r11/boot/VerMain.class").read_bytes(), False))
    ver_entries.append(("META-INF/versions/21/BOOT-INF/classes/rev/r11/boot/BootBody.class", ver_body, False))
    ver_entries.append(("META-INF/versions/21/BOOT-INF/classes/rev/r11/boot/OnlyBoot.class", only_boot, False))
    add("boot-ver.jar", ver_entries, BOOT.format(start="rev.r11.boot.VerMain") + "Multi-Release: true\n")

    war_base = (classes / "boot/warbase/rev/r11/boot/WarBody.class").read_bytes()
    war_ver = (classes / "boot/war21/rev/r11/boot/WarBody.class").read_bytes()
    war_entries = launcher_entries()
    war_entries.append(("WEB-INF/classes/rev/r11/boot/WarBody.class", war_base, False))
    war_entries.append(("WEB-INF/classes/rev/r11/boot/WarMain.class", (classes / "boot/rev/r11/boot/WarMain.class").read_bytes(), False))
    war_entries.append(("META-INF/versions/21/WEB-INF/classes/rev/r11/boot/WarBody.class", war_ver, False))
    add("war-ver.jar", war_entries, WAR.format(start="rev.r11.boot.WarMain") + "Multi-Release: true\n")

    print("packaged", len(built))
    return built


def run(cmd, timeout=60, cwd=None):
    try:
        p = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout, cwd=cwd)
        return p.returncode, (p.stdout or "") + (p.stderr or "")
    except subprocess.TimeoutExpired as e:
        out = (e.stdout or b"") + (e.stderr or b"")
        if isinstance(out, bytes):
            out = out.decode(errors="replace")
        return 124, out + "\nTIMEOUT\n"


def witness(dest, built, lib):
    jars = dest / "jars"
    lines = []
    java_exports = ["--add-exports=java.base/jdk.internal.misc=ALL-UNNAMED"]
    spring = ":".join(str(lib[n]) for n in (
        "spring-context-7.1.0.jar", "spring-beans-7.1.0.jar", "spring-core-7.1.0.jar",
        "spring-expression-7.1.0.jar", "spring-aop-7.1.0.jar", "spring-boot-4.2.0.jar",
        "spring-data-commons-4.2.0.jar",
    ))

    def rec(title, cmd, timeout=60, cwd=None):
        code, out = run(cmd, timeout=timeout, cwd=cwd)
        lines.append("## " + title + " (" + str(code) + ")")
        # Keep class-load lines for our packages and the program's own prints.
        kept = []
        for ln in out.splitlines():
            if ("rev.r11" in ln or "rev.r10" in ln or ln.startswith("Loaded ") is False) and (
                ln.startswith("[Loaded rev.") or not ln.startswith("[") or "ERR" in ln or "=" in ln
                or ln.startswith("fact ") or ln.startswith("imp ") or ln.startswith("svc ")
                or ln.startswith("gate ") or ln.startswith("comp ") or ln.startswith("split")
                or ln.startswith("idx") or ln.startswith("kind") or ln.startswith("too")
                or "ERR" in ln or ln.startswith("rev.")
            ):
                if ln.startswith("[Loaded ") and "rev." not in ln:
                    continue
                kept.append(ln)
        if len(kept) > 400:
            kept = kept[:200] + ["... %d lines ..." % len(kept)] + kept[-200:]
        lines.append("\n".join(kept))
        lines.append("")
        print("witness", title, code)

    app_cp = ":".join([str(jars / "app.jar"), str(jars / "lib.jar"), spring])
    rec("app", [JAVA, "-verbose:class"] + java_exports + ["-cp", app_cp, "rev.r11.lib.App"])
    rec("split-21", [JAVA, "-cp", ":".join([str(jars / n) for n in ("split-app.jar", "split-early.jar", "split-late.jar")]), "rev.r10.CallSplit"])
    rec("split-25", [str(JDK25), "-cp", ":".join([str(jars / n) for n in ("split-app.jar", "split-early.jar", "split-late.jar")]), "rev.r10.CallSplit"])
    rec("oddver", [JAVA, "-cp", str(dest / "classes/drive") + ":" + str(jars / "oddver.jar"), "Drive", "rev.r10.TooOld", "rev.r10.NotNum", "rev.r10.PadNine"])
    rec("kind", [JAVA, "-cp", str(jars / "kind.jar") + ":" + spring, "rev.r10.CallKind"])
    rec("parent", [JAVA, "-cp", str(jars / "parent.jar") + ":" + spring, "rev.r10.CallParent"])
    rec("loader", [JAVA, "-cp", str(jars / "loader.jar"), "rev.r10.CallLoader"])
    for name in (
        "boot-idx.jar", "boot-extra-idx.jar", "boot-extra-noidx.jar", "boot-sub-idx.jar",
        "boot-sub-noidx.jar", "boot-deep.jar", "boot-dup.jar", "boot-ver.jar", "war-ver.jar",
    ):
        rec(name, [JAVA, "-verbose:class", "-jar", str(jars / name)], timeout=90)
    (dest / "witness.txt").write_text("\n".join(lines))
    print("witness written", dest / "witness.txt")


def sweep_all(reports, built):
    jars = built

    def sweep(binary, name, *args):
        out = reports / name
        out.parent.mkdir(parents=True, exist_ok=True)
        cmd = [str(binary), "sweep", "-o", str(out)] + [str(a) for a in args]
        r = subprocess.run(cmd, capture_output=True, text=True)
        if r.returncode != 0:
            sys.stderr.write(r.stdout + r.stderr)
            sys.exit("sweep failed " + name)
        print("swept", name)

    both = [
        ("split.json", [jars["split-app.jar"], jars["split-early.jar"], jars["split-late.jar"]]),
        ("oddver.json", [jars["oddver.jar"]]),
        ("kind.json", [jars["kind.jar"]]),
        ("parent.json", [jars["parent.jar"]]),
        ("loader.json", [jars["loader.jar"]]),
        ("boot-idx.json", [jars["boot-idx.jar"]]),
    ]
    for name, args in both:
        sweep(JAGO, name, *args)
        sweep(PARENT, "parent-" + name, *args)
    for name in (
        "app.jar", "boot-extra-idx.jar", "boot-extra-noidx.jar", "boot-sub-idx.jar",
        "boot-sub-noidx.jar", "boot-deep.jar", "boot-dup.jar", "boot-ver.jar", "war-ver.jar",
    ):
        key = name.replace(".jar", "")
        args = [jars[name]]
        if name == "app.jar":
            args.append(jars["lib.jar"])
        sweep(JAGO, key + ".json", *args)
    # Determinism of the new seeds, three working directories.
    det_dir = reports / "det"
    det_dir.mkdir(exist_ok=True)
    for label, cwd in (("repo", REPO), ("tmp", Path("/tmp")), ("scratch", reports)):
        subprocess.run(
            [str(JAGO), "sweep", "-o", str(det_dir / (label + ".json")), str(jars["app.jar"]), str(jars["lib.jar"])],
            cwd=cwd, check=True,
        )
    a = (det_dir / "repo.json").read_bytes()
    b = (det_dir / "tmp.json").read_bytes()
    c = (det_dir / "scratch.json").read_bytes()
    print("DET app", "match" if a == b == c else "DIFFER")


def load(path):
    import json
    return json.loads(path.read_text())


def find_prim(rep, cls, value, prim="forName"):
    hits = []
    for p in rep.get("primitives") or []:
        w = p.get("where") or {}
        if w.get("class") == cls and prim in (p.get("primitive") or "") and (value is None or value in (p.get("value") or "") or (value == "" and not p.get("value"))):
            hits.append(p)
    return hits


def find_part(rep, cls, via):
    for p in rep.get("participants") or []:
        if p.get("class") == cls and any(via in v for v in (p.get("via") or [])):
            return p
    return None


def check(reports, dest):
    lines = []

    def ok(name, cond, detail):
        lines.append(("OK " if cond else "MISS ") + name + " | " + detail)
        print(lines[-1])

    split = load(reports / "split.json")
    odd = load(reports / "oddver.json")
    kind = load(reports / "kind.json")
    parent = load(reports / "parent.json")
    loader = load(reports / "loader.json")
    idx = load(reports / "boot-idx.json")
    app = load(reports / "app.json")

    ok("split Float", find_prim(split, "rev/r10/Split", "java.lang.Float"), "v21 body")
    ok("split Double", find_prim(split, "rev/r10/Split", "java.lang.Double"), "v17 body")
    ok("split Thread", find_prim(split, "rev/r10/Split", "java.lang.Thread"), "v25 body")
    ok("TooOld Byte", find_prim(odd, "rev/r10/TooOld", "java.lang.Byte"), "versions/8")
    ok("idx String", find_prim(idx, "rev/r10/IdxBody", "java.lang.String"), "idx-a")
    ok("idx Integer", find_prim(idx, "rev/r10/IdxBody", "java.lang.Integer"), "idx-c")
    ok("Kind participant", find_part(kind, "rev/r10/Kind", "ApplicationContextInitializer"), "versioned body")
    ok("Kind forName", find_prim(kind, "rev/r10/Kind", "java.lang.String"), "versioned hit")
    ok("Parentage forName", find_prim(parent, "rev/r10/Parentage", "java.lang.Integer"), "versioned hit")
    ok("VerLoader forName", find_prim(loader, "rev/r10/VerLoader", "java.lang.Double"), "versioned hit")
    natives = [p for p in (kind.get("primitives") or []) if p.get("primitive") == "native method" and (p.get("where") or {}).get("class") == "rev/r10/Kind"]
    ok("Kind native", bool(natives), "probe")
    extends = [p for p in (loader.get("primitives") or []) if "ClassLoader" in (p.get("primitive") or "") and (p.get("where") or {}).get("class") == "rev/r10/VerLoader"]
    ok("VerLoader extends", bool(extends), "synthetic row")

    # Closure and registration rows on the round-11 app.
    expect = [
        ("rev/r11/lib/SuperBase", "java.lang.Void"),
        ("rev/r11/lib/Face", "java.lang.CharSequence"),
        ("rev/r11/lib/AnonHost$1", "java.lang.Appendable"),
        ("rev/r11/lib/Hue$1", "java.lang.Comparable"),
        ("rev/r11/lib/Rec", "java.util.Random"),
        ("rev/r11/lib/AnnHid", "java.lang.Float"),
        ("rev/r11/lib/LamTarget", "java.lang.Runnable"),
        ("rev/r11/lib/SubA", "java.lang.Cloneable"),
        ("rev/r11/lib/SigArg", "java.lang.Iterable"),
        ("rev/r11/lib/CtorTarget", "java.lang.Process"),
        ("rev/r11/lib/ArrElem", "java.lang.Number"),
        ("rev/r11/lib/Boom", "java.lang.Throwable"),
        ("rev/r11/lib/Hop3", "java.lang.Package"),
        ("rev/r11/lib/OnlyVar", "java.lang.Module"),
        ("rev/r11/lib/OnlyStr", "java.lang.StackTraceElement"),
        ("rev/r11/lib/OnlyFact", "java.lang.ThreadGroup"),
        ("rev/r11/lib/DepLib", "java.lang.Short"),
        ("rev/r11/lib/DepLf", "java.lang.Double"),
        ("rev/r11/lib/DepCrlf", "java.lang.Byte"),
        ("rev/r11/lib/DepImp", "java.lang.Character"),
        ("rev/r11/lib/DepSvc", "java.lang.Compiler"),
        ("rev/r11/lib/DepComp", "java.lang.InheritableThreadLocal"),
        ("rev/r11/lib/MyCond", "java.util.Date"),
        ("rev/r11/lib/ExtVar", "java.lang.Boolean"),
        ("rev/r11/lib/ParentCond", "java.util.Calendar"),
        ("rev/r11/lib/Messages", "java.util.Currency"),
        ("rev/r11/lib/DepLoader", "java.lang.ModuleLayer"),
        ("rev/r11/lib/XmlHid", "java.util.Timer"),
        ("rev/r11/lib/Right", "java.lang.Long"),
    ]
    for cls, value in expect:
        ok("row " + cls + " " + value, bool(find_prim(app, cls, value)), "app sweep")
    hid = find_prim(app, "rev/r11/lib/Hid", "java.lang.Integer")
    ok("Hid.clazz forName ABSENT", not hid, "custom suffix; present would mean the sweep read it")

    for cls, via in (
        ("rev/r11/lib/ExtVar", "Condition"),
        ("rev/r11/lib/Child", "Condition"),
        ("rev/r11/lib/UseMid", "Condition"),
        ("rev/r11/lib/MyReg", "ImportBeanDefinitionRegistrar"),
        ("rev/r11/lib/MyCond", "Condition"),
        ("rev/r11/lib/DepLib", "spring.factories"),
        ("rev/r11/lib/OnlyFact", "spring.factories"),
        ("rev/r11/lib/DepLf", "spring.factories"),
        ("rev/r11/lib/DepCrlf", "spring.factories"),
        ("rev/r11/lib/DepImp", ".imports"),
        ("rev/r11/lib/DepSvc", "services"),
    ):
        ok("part " + cls, find_part(app, cls, via) is not None, via)

    # Primitive classification on Prims. The calls share main.
    def site(prim_sub):
        hits = []
        for p in app.get("primitives") or []:
            w = p.get("where") or {}
            if w.get("class") == "rev/r11/lib/Prims" and prim_sub in (p.get("primitive") or ""):
                hits.append(p)
        return hits

    for member, prim, status, value in (
        ("findClass", "findClass", "static", "java/lang/String"),
        ("findVirtual", "findVirtual", "open", None),
        ("findStatic", "findStatic", "open", None),
        ("findConstructor", "findConstructor", "open", None),
        ("forName3", "forName", "open", None),
        ("fromDesc", "fromMethodDescriptorString", "open", None),
        ("service", "ServiceLoader.load", "static", "rev/r11/lib/Marker"),
        ("bundle", "getBundle", "static", "rev.r11.lib.Messages"),
        ("intro", "getBeanInfo", "static", "java/lang/String"),
        ("proxy", "newProxyInstance", "open", None),
        ("meta", "metafactory", "open", None),
        ("ois", "ObjectInputStream", "open", None),
        ("script", "ScriptEngineManager", "open", None),
        ("exec", "Runtime.exec", "open", None),
        ("pb", "ProcessBuilder", "open", None),
        ("jndi", "InitialContext", "open", None),
        ("unsafe", "Unsafe", "open", None),
        ("hidden", "defineHiddenClass", "open", None),
        ("define", "defineClass", "open", None),
    ):
        hits = site(prim)
        good = bool(hits) and all(h.get("status") == status for h in hits)
        if value:
            good = good and any(value in (h.get("value") or "") for h in hits)
        detail = "; ".join("%s %s %s" % (h.get("status"), h.get("primitive"), h.get("value")) for h in hits) or "none"
        ok("prim " + member, good, detail)

    # Paths must not be static when two constants join.
    path_rows = []
    for p in app.get("primitives") or []:
        w = p.get("where") or {}
        if w.get("class") == "rev/r11/lib/Paths":
            path_rows.append("%s %s %s %s" % (w.get("member"), p.get("status"), p.get("primitive"), p.get("value")))
    lines.append("PATHS")
    lines.extend(path_rows)
    for row in path_rows:
        print("PATH", row)

    # Boot-archive bodies the sweep may or may not read.
    for jar, cls, value in (
        ("boot-extra-idx", "rev/r11/boot/Extra", "java.lang.StrictMath"),
        ("boot-extra-noidx", "rev/r11/boot/Extra", "java.lang.StrictMath"),
        ("boot-sub-idx", "rev/r11/boot/Sub", "java.util.UUID"),
        ("boot-sub-noidx", "rev/r11/boot/Sub", "java.util.UUID"),
        ("boot-deep", "rev/r11/boot/Deep", "java.util.Currency"),
        ("boot-dup", "rev/r11/boot/BootDup", "java.lang.String"),
        ("boot-ver", "rev/r11/boot/BootBody", "java.util.Locale"),
        ("boot-ver", "rev/r11/boot/OnlyBoot", "java.lang.Compiler"),
        ("war-ver", "rev/r11/boot/WarBody", "java.lang.Math"),
    ):
        rep = load(reports / (jar + ".json"))
        hits = find_prim(rep, cls, value)
        lines.append(("ROW " if hits else "NOROW ") + jar + " " + cls + " " + value)
        print(lines[-1])

    (dest / "findings.txt").write_text("\n".join(lines) + "\n")
    print("findings", dest / "findings.txt")


def audit_static(report_path, classes, out_path):
    rep = load(report_path)
    # javap every static site whose class we compiled.
    text = []
    seen = set()
    n = 0
    flagged = 0
    for p in rep.get("primitives") or []:
        if p.get("status") != "static":
            continue
        w = p.get("where") or {}
        cls = w.get("class") or ""
        member = w.get("member") or ""
        key = (cls, member, p.get("value"))
        if key in seen:
            continue
        seen.add(key)
        n += 1
        if n > 80:
            break
        java = cls.replace("/", ".")
        cp = str(classes / "app") + ":" + str(classes / "lib") + ":" + str(classes / "libspring") + ":" + str(classes / "v21")
        r = subprocess.run([JAVAP, "-c", "-p", "-cp", cp, java], capture_output=True, text=True)
        body = method_body(r.stdout, member)
        bad = []
        for ln in body:
            s = ln.strip()
            for op in ("if", "goto", "tableswitch", "lookupswitch", "getstatic", "getfield", "aload", "aaload"):
                if s.startswith(op):
                    bad.append(s)
                    break
        flag = "FLAG" if bad else "clean"
        if bad:
            flagged += 1
        text.append("%s %s %s value=%s" % (flag, cls, member, p.get("value")))
        if bad:
            text.extend("  " + b for b in bad[:8])
    text.insert(0, "static sites audited %d flagged %d" % (n, flagged))
    out_path.write_text("\n".join(text) + "\n")
    print("\n".join(text[:30]))


def method_body(javap_text, member):
    # member is name + descriptor. Match the name and the descriptor's
    # parameter list as javap prints it, by the method name token.
    name = member.split("(")[0]
    lines = javap_text.splitlines()
    body = []
    grab = False
    for ln in lines:
        if not grab and ln.strip().startswith(("public ", "private ", "protected ", "static ")) or (not grab and name + "(" in ln and ln.strip().endswith(";")):
            if name + "(" in ln and not grab:
                grab = True
                continue
        if grab:
            if ln.strip().endswith(";") and "Code:" not in ln and body:
                break
            body.append(ln)
            if ln.strip() == "return" or ln.strip().startswith("athrow"):
                # keep going; a method can have more than one return
                pass
    return body


def write_sources(src):
    src.mkdir(parents=True, exist_ok=True)
    (src / "Lib.java").write_text(LIB)
    (src / "LibSpring.java").write_text(LIB_SPRING)
    (src / "V21.java").write_text(V21)
    (src / "Hid.java").write_text(HID)
    (src / "Right.java").write_text(RIGHT)
    (src / "Marker.java").write_text(MARKER)
    (src / "DepSvc.java").write_text(DEP_SVC)
    (src / "App.java").write_text(APP)
    (src / "Prims.java").write_text(PRIMS)
    (src / "Paths.java").write_text(PATHS)
    (src / "Straight.java").write_text(straight_source())
    (src / "Body.java").write_text(BODY)
    boot = src / "boot"
    boot.mkdir(exist_ok=True)
    for fname, text in BOOT_MAINS.items():
        (boot / fname).write_text(text)
    for name, text in BOOT_VARIANTS.items():
        d = src / "boot" / name
        d.mkdir(parents=True, exist_ok=True)
        kind = "public class "
        fname = "V.java"
        for line in text.splitlines():
            if kind in line:
                fname = line.split(kind, 1)[1].split()[0] + ".java"
                break
        (d / fname).write_text(text)


def straight_source():
    methods = []
    calls = []
    for i, name in enumerate(STRAIGHT):
        methods.append('    public static void s%02d() throws Exception { Class.forName("%s"); }' % (i, name))
        calls.append("        s%02d();" % i)
    return (
        "package rev.r11.lib;\n"
        "public class Straight {\n"
        "    public static void main(String[] args) throws Exception {\n"
        + "\n".join(calls) + "\n"
        "        System.out.println(\"straight=\" + " + str(len(STRAIGHT)) + ");\n"
        "    }\n"
        + "\n".join(methods) + "\n"
        "}\n"
    )


LOAD = '''
    static void name(String n) {
        try { Class.forName(n); }
        catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); }
    }
'''

# Each class carries its own ldc. A shared helper would make the
# forName's argument a local, which is a different question.
def clinit(const):
    return (
        "    static { try { Class.forName(\"%s\"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }\n" % const
    )


LIB = r'''
package rev.r11.lib;

import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.util.ListResourceBundle;

class SuperBase {
    static { try { Class.forName("java.lang.Void"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

interface Face {
    default String go() {
        try { Class.forName("java.lang.CharSequence"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
        return "face";
    }
}

class AnonHost {
    static String go() {
        Object o = new Object() {
            public String toString() {
                try { Class.forName("java.lang.Appendable"); }
                catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
                return "anon";
            }
        };
        return o.toString();
    }
}

enum Hue {
    RED {
        public String tag() {
            try { Class.forName("java.lang.Comparable"); }
            catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
            return "red";
        }
    };
    public String tag() { return "base"; }
}

record Rec(String s) {
    public Rec {
        try { Class.forName("java.util.Random"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
    }
}

class AnnHid {
    static { try { Class.forName("java.lang.Float"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

@Retention(RetentionPolicy.RUNTIME)
@interface Gate {
    Class<?> value() default AnnHid.class;
}

class LamTarget {
    static void go() {
        try { Class.forName("java.lang.Runnable"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
    }
}

sealed class Seal permits SubA {
    static void go() {}
}

final class SubA extends Seal {
    static { try { Class.forName("java.lang.Cloneable"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

class SigArg {
    static { try { Class.forName("java.lang.Iterable"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

class SigHost {
    public java.util.List<SigArg> names;
    static void go() {}
}

class CtorTarget {
    CtorTarget() {
        try { Class.forName("java.lang.Process"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
    }
}

class ArrElem {
    static { try { Class.forName("java.lang.Number"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

class Boom extends Exception {
    static { try { Class.forName("java.lang.Throwable"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

class Hop1 {
    static String go() { return Hop2.go(); }
}
class Hop2 {
    static String go() { return Hop3.go(); }
}
class Hop3 {
    static String go() {
        try { Class.forName("java.lang.Package"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
        return "hop";
    }
}

class VarRef {
    static String hit() { return "var-base"; }
}

class DepLib {
    static { try { Class.forName("java.lang.Short"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}
class DepLf {
    static { try { Class.forName("java.lang.Double"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}
class DepCrlf {
    static { try { Class.forName("java.lang.Byte"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}
class DepImp {
    static { try { Class.forName("java.lang.Character"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

class DepComp {
    static { try { Class.forName("java.lang.InheritableThreadLocal"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

class Messages extends ListResourceBundle {
    static { try { Class.forName("java.util.Currency"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
    protected Object[][] getContents() { return new Object[][]{{"k", "v"}}; }
}

class DepLoader extends ClassLoader {
    static void ping() {
        try { Class.forName("java.lang.ModuleLayer"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
    }
}

class XmlHid {
    static { try { Class.forName("java.util.Timer"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}
'''

LIB_SPRING = r'''
package rev.r11.lib;

import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import org.springframework.context.annotation.Condition;
import org.springframework.context.annotation.ConditionContext;
import org.springframework.context.annotation.Conditional;
import org.springframework.context.annotation.Import;
import org.springframework.context.annotation.ImportBeanDefinitionRegistrar;
import org.springframework.core.type.AnnotatedTypeMetadata;
import org.springframework.stereotype.Component;

class ParentCond implements Condition {
    static { try { Class.forName("java.util.Calendar"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
    public boolean matches(ConditionContext c, AnnotatedTypeMetadata m) { return true; }
}

class MyReg implements ImportBeanDefinitionRegistrar {}

class MyCond implements Condition {
    public boolean matches(ConditionContext c, AnnotatedTypeMetadata m) {
        try { Class.forName("java.util.Date"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
        return true;
    }
}

@Retention(RetentionPolicy.RUNTIME)
@Import(MyReg.class)
@interface EnableMine {}

@Retention(RetentionPolicy.RUNTIME)
@Conditional(MyCond.class)
@interface WhenMine {}

@Retention(RetentionPolicy.RUNTIME)
@Component
@interface Stereo {}

interface MidFace extends Condition {}

class ExtVar {
    static String go() { return "ext-base"; }
}
'''

V21 = r'''
package rev.r11.lib;

import org.springframework.context.annotation.Condition;
import org.springframework.context.annotation.ConditionContext;
import org.springframework.core.type.AnnotatedTypeMetadata;

class VarRef {
    static String hit() { return OnlyVar.touch(); }
}

class OnlyVar {
    static String touch() {
        try { Class.forName("java.lang.Module"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
        return "only-var";
    }
}

class OnlyStr {
    static { try { Class.forName("java.lang.StackTraceElement"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

class OnlyFact {
    static { try { Class.forName("java.lang.ThreadGroup"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}

class ExtVar implements Condition {
    static String go() { return "ext-21"; }
    public boolean matches(ConditionContext c, AnnotatedTypeMetadata m) {
        try { Class.forName("java.lang.Boolean"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
        return true;
    }
}
'''

HID = r'''
package rev.r11.lib;
public class Hid {
    public static String go() {
        try { Class.forName("java.lang.Integer"); }
        catch (ClassNotFoundException e) { throw new IllegalStateException(e); }
        return "hid";
    }
}
'''

RIGHT = r'''
package rev.r11.lib;
class Right {
    static { try { Class.forName("java.lang.Long"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }
}
'''

APP = r'''
package rev.r11.lib;

import java.util.function.Supplier;
import org.springframework.boot.context.annotation.ImportCandidates;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.index.CandidateComponentsIndex;
import org.springframework.context.index.CandidateComponentsIndexLoader;
import org.springframework.context.support.GenericXmlApplicationContext;
import org.springframework.core.io.support.SpringFactoriesLoader;

public class App {
    interface Act { void run() throws Exception; }

    static void step(String name, Act act) {
        try {
            act.run();
        } catch (Throwable t) {
            System.out.println(name + " ERR " + t.getClass().getName() + " " + t.getMessage());
        }
    }

    public static void main(String[] args) throws Exception {
        step("super", () -> { new Sub(); System.out.println("super=ok"); });
        step("face", () -> System.out.println("face=" + new UseFace().go()));
        step("anon", () -> System.out.println("anon=" + AnonHost.go()));
        step("enum", () -> System.out.println("enum=" + Hue.RED.tag()));
        step("record", () -> { new Rec("a"); System.out.println("record=ok"); });
        step("lambda", () -> { Runnable r = LamTarget::go; r.run(); System.out.println("lambda=ok"); });
        step("ctorref", () -> { Supplier<CtorTarget> s = CtorTarget::new; s.get(); System.out.println("ctorref=ok"); });
        step("seal", () -> { Seal.go(); System.out.println("seal=ok"); });
        step("sig", () -> { SigHost.go(); System.out.println("sig=ok"); });
        step("array", () -> { ArrElem[] a = new ArrElem[0]; System.out.println("array=" + a.length); });
        step("ex", () -> { try { throw new Boom(); } catch (Boom e) { System.out.println("ex=caught"); } });
        step("hop", () -> System.out.println("hop=" + Hop1.go()));
        step("var", () -> System.out.println("var=" + VarRef.hit()));
        step("onlystr", () -> { Class.forName("rev.r11.lib.OnlyStr"); System.out.println("onlystr=ok"); });
        step("ext", () -> System.out.println("ext=" + ExtVar.go()));
        step("child", () -> { new Child(); System.out.println("child=ok"); });
        step("mid", () -> { new UseMid(); System.out.println("mid=ok"); });
        step("cond", () -> { new MyCond().matches(null, null); System.out.println("cond=ok"); });
        step("gate", () -> {
            Gate g = UseGate.class.getAnnotation(Gate.class);
            System.out.println("gate=" + (g == null ? "null" : g.value().getName()));
            if (g != null) Class.forName(g.value().getName());
        });
        step("stereo", () -> System.out.println("stereo=" + Marked.class.getAnnotations().length));
        step("enable", () -> System.out.println("enable=" + BootApp.class.getAnnotations().length));
        step("when", () -> System.out.println("when=" + WhenApp.class.getAnnotations().length));
        step("loader", () -> { DepLoader.ping(); System.out.println("loader=ok"); });
        step("bundle", () -> { java.util.ResourceBundle.getBundle("rev.r11.lib.Messages"); System.out.println("bundle=ok"); });
        step("facts", () -> {
            for (String n : SpringFactoriesLoader.loadFactoryNames(ApplicationContextInitializer.class, App.class.getClassLoader())) {
                if (n.startsWith("rev.r11.")) {
                    System.out.println("fact " + n);
                    Class.forName(n);
                }
            }
        });
        step("imports", () -> {
            for (String n : ImportCandidates.load(ApplicationContextInitializer.class, App.class.getClassLoader()).getCandidates()) {
                if (n.startsWith("rev.r11.")) {
                    System.out.println("imp " + n);
                    Class.forName(n);
                }
            }
        });
        step("svc", () -> {
            for (Marker m : java.util.ServiceLoader.load(Marker.class)) {
                System.out.println("svc " + m.getClass().getName());
            }
        });
        step("comp", () -> {
            CandidateComponentsIndex idx = CandidateComponentsIndexLoader.loadIndex(App.class.getClassLoader());
            System.out.println("comp-index " + (idx == null ? "null" : "yes"));
            if (idx != null) {
                System.out.println("comp-a " + idx.getCandidateTypes("rev.r11.lib", "org.springframework.stereotype.Component"));
                System.out.println("comp-b " + idx.getCandidateTypes("org.springframework.stereotype.Component", "rev.r11.lib"));
                for (String n : idx.getCandidateTypes("rev.r11.lib", "org.springframework.stereotype.Component")) {
                    if (n.startsWith("rev.r11.")) Class.forName(n);
                }
            }
        });
        step("xml", () -> {
            GenericXmlApplicationContext c = new GenericXmlApplicationContext();
            c.load("beans.xml");
            System.out.println("xml=loaded");
        });
        step("body", () -> Body.main(new String[0]));
        step("prims", () -> Prims.main(new String[0]));
        step("paths", () -> Paths.main(new String[0]));
        step("straight", () -> Straight.main(new String[0]));
        System.out.println("app-done");
    }
}

class Sub extends SuperBase {}

class UseFace implements Face {}

@Gate
class UseGate {}

class Child extends ParentCond {}

class UseMid implements MidFace {
    public boolean matches(org.springframework.context.annotation.ConditionContext c, org.springframework.core.type.AnnotatedTypeMetadata m) { return true; }
}

@EnableMine
class BootApp {}

@WhenMine
class WhenApp {}

@Stereo
class Marked {}
'''

PRIMS = r'''
package rev.r11.lib;

import java.lang.invoke.LambdaMetafactory;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Proxy;

public class Prims {
    public static void noop() {}

    static void step(String name, App.Act act) {
        try { act.run(); System.out.println("prim " + name + "=ok"); }
        catch (Throwable t) { System.out.println("prim " + name + " ERR " + t.getClass().getName()); }
    }

    public static void main(String[] args) {
        step("findVirtual", () -> MethodHandles.lookup().findVirtual(String.class, "length", MethodType.methodType(int.class)));
        step("findStatic", () -> MethodHandles.lookup().findStatic(java.util.Collections.class, "emptyList", MethodType.methodType(java.util.List.class)));
        step("findConstructor", () -> MethodHandles.lookup().findConstructor(Object.class, MethodType.methodType(void.class)));
        step("findClass", () -> MethodHandles.lookup().findClass("java.lang.String"));
        step("define", () -> MethodHandles.lookup().defineClass(new byte[]{1, 2, 3}));
        step("hidden", () -> MethodHandles.lookup().defineHiddenClass(new byte[]{1}, true, MethodHandles.Lookup.ClassOption.NESTMATE));
        step("fromDesc", () -> MethodType.fromMethodDescriptorString("(I)V", Prims.class.getClassLoader()));
        step("forName3", () -> Class.forName("java.lang.Integer", false, Prims.class.getClassLoader()));
        step("proxy", () -> Proxy.newProxyInstance(Prims.class.getClassLoader(), new Class<?>[]{Runnable.class}, (p, m, a) -> null));
        step("meta", () -> LambdaMetafactory.metafactory(
            MethodHandles.lookup(), "run", MethodType.methodType(Runnable.class),
            MethodType.methodType(void.class),
            MethodHandles.lookup().findStatic(Prims.class, "noop", MethodType.methodType(void.class)),
            MethodType.methodType(void.class)));
        step("lambda", () -> { Runnable r = Prims::noop; r.run(); });
        step("service", () -> java.util.ServiceLoader.load(Marker.class));
        step("bundle", () -> java.util.ResourceBundle.getBundle("rev.r11.lib.Messages"));
        step("intro", () -> java.beans.Introspector.getBeanInfo(String.class));
        step("ois", () -> new java.io.ObjectInputStream(new java.io.ByteArrayInputStream(new byte[]{0})));
        step("script", () -> new javax.script.ScriptEngineManager());
        step("exec", () -> Runtime.getRuntime().exec("/usr/bin/true"));
        step("pb", () -> new ProcessBuilder("/usr/bin/true"));
        step("jndi", () -> new javax.naming.InitialContext());
        step("unsafe", () -> sun.misc.Unsafe.getUnsafe());
        step("internal", () -> jdk.internal.misc.Unsafe.getUnsafe());
        step("ccl", () -> Thread.currentThread().setContextClassLoader(Prims.class.getClassLoader()));
        step("prop", () -> System.setProperty("java.protocol.handler.pkgs", "rev.r11.handlers"));
        step("inst", () -> inst(null));
    }

    public static void inst(java.lang.instrument.Instrumentation agent) {
        agent.addTransformer(null);
    }
}
'''

PATHS = r'''
package rev.r11.lib;

public class Paths {
    static String field = "java.lang.String";

    public static void main(String[] args) throws Exception {
        both(true);
        both(false);
        local();
        fromField();
        ternary(true);
        ternary(false);
        switched(1);
        switched(2);
        concat("java.lang.");
        loop();
        handler();
        fin(true);
        System.out.println("paths=ok");
    }

    static void both(boolean b) throws Exception {
        String s;
        if (b) s = "java.lang.String";
        else s = "java.lang.Integer";
        Class.forName(s);
    }

    static void local() throws Exception {
        String s = "java.lang.String";
        Class.forName(s);
    }

    static void fromField() throws Exception {
        Class.forName(field);
    }

    static void ternary(boolean b) throws Exception {
        Class.forName(b ? "java.lang.String" : "java.lang.Integer");
    }

    static void switched(int i) throws Exception {
        Class.forName(switch (i) {
            case 1 -> "java.lang.String";
            default -> "java.lang.Integer";
        });
    }

    static void concat(String p) throws Exception {
        Class.forName(p + "String");
    }

    static void loop() throws Exception {
        String s = "java.lang.Integer";
        for (int i = 0; i < 1; i++) s = "java.lang.String";
        Class.forName(s);
    }

    static void handler() throws Exception {
        String s = "java.lang.String";
        try {
            if (Boolean.TRUE) throw new RuntimeException();
            s = "java.lang.Integer";
        } catch (RuntimeException e) {
            s = "java.lang.Double";
        }
        Class.forName(s);
    }

    static void fin(boolean t) throws Exception {
        String s = "java.lang.String";
        try {
            if (t) s = "java.lang.Integer";
        } finally {
            s = "java.lang.Double";
        }
        Class.forName(s);
    }
}
'''

BODY = r'''
package rev.r11.lib;

public class Body {
    public static void main(String[] args) throws Exception {
        java.io.InputStream in = Body.class.getResourceAsStream("Hid.clazz");
        byte[] b = in.readAllBytes();
        Class<?> c = new Loader().define(b);
        System.out.println("clazz=" + c.getMethod("go").invoke(null));
    }

    static class Loader extends ClassLoader {
        Class<?> define(byte[] b) {
            return defineClass("rev.r11.lib.Hid", b, 0, b.length);
        }
    }
}
'''

MARKER = '''package rev.r11.lib;\npublic interface Marker {}\n'''

DEP_SVC = '''package rev.r11.lib;\npublic class DepSvc implements Marker {\n    public DepSvc() {}\n    static { try { Class.forName("java.lang.Compiler"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }\n}\n'''

BOOT_MAINS = {
    "ExtraMain.java": '''package rev.r11.boot;\npublic class ExtraMain {\n    public static void main(String[] args) {\n        try { System.out.println(Extra.hit()); }\n        catch (Throwable t) { System.out.println("extra-err " + t.getClass().getName()); }\n    }\n}\n''',
    "SubMain.java": '''package rev.r11.boot;\npublic class SubMain {\n    public static void main(String[] args) {\n        try { System.out.println(Sub.hit()); }\n        catch (Throwable t) { System.out.println("sub-err " + t.getClass().getName()); }\n    }\n}\n''',
    "DeepMain.java": '''package rev.r11.boot;\npublic class DeepMain {\n    public static void main(String[] args) {\n        try {\n            Class.forName("rev.r11.boot.Deep");\n            System.out.println("deep-loaded");\n        } catch (ClassNotFoundException e) {\n            System.out.println("deep-missing");\n        }\n    }\n}\n''',
    "VerMain.java": '''package rev.r11.boot;\npublic class VerMain {\n    public static void main(String[] args) {\n        System.out.println(BootBody.hit());\n        try {\n            Class.forName("rev.r11.boot.OnlyBoot");\n            System.out.println("onlyboot-loaded");\n        } catch (ClassNotFoundException e) {\n            System.out.println("onlyboot-missing");\n        }\n    }\n}\n''',
    "WarMain.java": '''package rev.r11.boot;\npublic class WarMain {\n    public static void main(String[] args) {\n        System.out.println(WarBody.hit());\n    }\n}\n''',
}

BOOT_VARIANTS = {
    "extra": "package rev.r11.boot;\nclass Extra {\n    static { try { Class.forName(\"java.lang.StrictMath\"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }\n    static String hit() { return \"extra\"; }\n}\n",
    "sub": "package rev.r11.boot;\nclass Sub {\n    static { try { Class.forName(\"java.util.UUID\"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }\n    static String hit() { return \"sub\"; }\n}\n",
    "deep": "package rev.r11.boot;\npublic class Deep {\n    static { try { Class.forName(\"java.util.Currency\"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }\n    public static String hit() { return \"deep\"; }\n}\n",
    "marker": "package rev.r11.boot;\npublic class Inner {}\n",
    "dupfirst": "package rev.r11.boot;\npublic class BootDup {\n    public static void main(String[] args) {\n        try { Class.forName(\"java.lang.String\"); } catch (ClassNotFoundException e) { throw new IllegalStateException(e); }\n        System.out.println(\"dup-first\");\n    }\n}\n",
    "duplast": "package rev.r11.boot;\npublic class BootDup {\n    public static void main(String[] args) { System.out.println(\"dup-last\"); }\n}\n",
    "verbase": "package rev.r11.boot;\npublic class BootBody {\n    public static String hit() { return \"boot-base\"; }\n}\n",
    "ver21": "package rev.r11.boot;\npublic class BootBody {\n    public static String hit() {\n        try { Class.forName(\"java.util.Locale\"); } catch (ClassNotFoundException e) { throw new IllegalStateException(e); }\n        return \"boot-21\";\n    }\n}\n",
    "onlyboot": "package rev.r11.boot;\npublic class OnlyBoot {\n    static { try { Class.forName(\"java.lang.Compiler\"); } catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }\n}\n",
    "warbase": "package rev.r11.boot;\npublic class WarBody {\n    public static String hit() { return \"war-base\"; }\n}\n",
    "war21": "package rev.r11.boot;\npublic class WarBody {\n    public static String hit() {\n        try { Class.forName(\"java.lang.Math\"); } catch (ClassNotFoundException e) { throw new IllegalStateException(e); }\n        return \"war-21\";\n    }\n}\n",
}


# BOOT_MAINS defines Extra, Sub, Deep in the same file as the mains, so
# compiling Mains.java produces Extra.class next to ExtraMain. The plain
# jars for extra/sub/deep are compiled from the variant files into their
# own directories. Mains.java is compiled into classes/boot and would
# also emit Extra.class (the copy inside the boot classes). That copy is
# an app class of the boot jar, which would make the nested-jar copy a
# variant. ExtraMain's boot jar must NOT contain Extra.class under
# BOOT-INF/classes, or the question (is the nested jar read?) collapses.
# compile_all compiles Mains.java as one file, so Extra.class lands in
# classes/boot. boot_classes() only packs the named mains. Good.

if __name__ == "__main__":
    main()
