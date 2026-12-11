#!/usr/bin/env python3
"""Round-12 seeds. Jars stay under scratch-root. Nothing here is a module.

Each case says what a correct sweep must report and what the JVM did.
The script writes a text report; it exits 0 even when a case is a miss.
"""

import json
import os
import shutil
import subprocess
import sys
import zipfile
from pathlib import Path

PET = Path("/Volumes/Storage/worktrees/jago-petclinic/spring-petclinic/target/spring-petclinic-4.0.0-SNAPSHOT.jar")
JAGO = Path("/Volumes/Storage/worktrees/jago-review-t4r12-bin/jago")
JAVA_HOME = Path(subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip())
JAVAC = str(JAVA_HOME / "bin/javac")
JAVA = str(JAVA_HOME / "bin/java")
JAVAP = str(JAVA_HOME / "bin/javap")

CLINIT = (
    "    static { try { Class.forName(\"%s\"); }"
    " catch (ClassNotFoundException e) { throw new ExceptionInInitializerError(e); } }\n"
)


def run(cmd, timeout=90, cwd=None):
    r = subprocess.run(cmd, capture_output=True, text=True, timeout=timeout, cwd=cwd)
    return r.returncode, r.stdout + r.stderr


def write_zip(path, entries, manifest=None, directories=False):
    path.parent.mkdir(parents=True, exist_ok=True)
    names = []
    with zipfile.ZipFile(path, "w") as z:
        if manifest is not None:
            if isinstance(manifest, str):
                manifest = manifest.encode()
            if not manifest.endswith(b"\n"):
                manifest += b"\n"
            info = zipfile.ZipInfo("META-INF/MANIFEST.MF")
            z.writestr(info, manifest)
            names.append("META-INF/MANIFEST.MF")
        for name, data, stored in entries:
            info = zipfile.ZipInfo(name)
            info.compress_type = zipfile.ZIP_STORED if stored else zipfile.ZIP_DEFLATED
            z.writestr(info, data)
            names.append(name)
        if directories:
            dirs = set()
            for name in names:
                parts = name.split("/")
                for i in range(1, len(parts)):
                    dirs.add("/".join(parts[:i]) + "/")
            for d in sorted(dirs):
                info = zipfile.ZipInfo(d)
                info.external_attr = 0o40755 << 16
                info.compress_type = zipfile.ZIP_STORED
                z.writestr(info, b"")


def compile_all(src, dest, classpath):
    dest.mkdir(parents=True, exist_ok=True)
    files = [str(p) for p in src.rglob("*.java")]
    cmd = [JAVAC, "-encoding", "UTF-8", "-g", "--release", "21", "-d", str(dest)]
    if classpath:
        cmd += ["-cp", classpath]
    cmd += files
    code, out = run(cmd)
    if code != 0:
        sys.exit(out)


def class_bytes(classes, name):
    return (classes / (name + ".class")).read_bytes()


def prims(rep, cls=None, needle=None):
    out = []
    for p in rep.get("primitives") or []:
        c = p.get("class") or ""
        if cls and c != cls:
            continue
        if needle and needle not in (p.get("primitive") or ""):
            continue
        out.append(p)
    return out


def fmt(p):
    return "%s#%s line %s %s %s value=%s" % (
        p.get("class"), p.get("member"), p.get("line"), p.get("status"),
        p.get("primitive"), p.get("value"))


def sweep(jar, extra, out_path):
    cmd = [str(JAGO), "sweep", "-o", str(out_path), str(jar)]
    cmd += [str(x) for x in extra]
    code, err = run(cmd, timeout=180)
    if code != 0:
        sys.exit("sweep failed %s\n%s" % (jar, err))
    return json.loads(out_path.read_text())


def javap_line(classes, cls, needle):
    code, out = run([JAVAP, "-c", "-p", "-classpath", str(classes), cls.replace("/", ".")])
    lines = []
    current = None
    for ln in out.splitlines():
        if ln.startswith("  ") and ln.endswith(";") and "(" in ln and not ln.startswith("   "):
            current = ln.strip()
        if needle in ln and "invoke" in ln:
            lines.append((current, ln.strip()))
    return lines


def main():
    root = Path(subprocess.check_output(["scratch-root"], text=True).strip())
    dest = root / "jago-review-t4r12-attack"
    if dest.exists():
        shutil.rmtree(dest)
    src = dest / "src"
    classes = dest / "classes"
    jars = dest / "jars"
    reports = dest / "reports"
    for p in (src, jars, reports):
        p.mkdir(parents=True)

    lib = dest / "lib"
    lib.mkdir()
    want = [
        "spring-core-7.1.0.jar", "spring-beans-7.1.0.jar", "spring-context-7.1.0.jar",
        "spring-expression-7.1.0.jar", "spring-aop-7.1.0.jar", "commons-logging-1.4.0.jar",
    ]
    found = {}
    with zipfile.ZipFile(PET) as z:
        loader = []
        for info in z.infolist():
            base = os.path.basename(info.filename)
            if base in want and base not in found:
                target = lib / base
                target.write_bytes(z.read(info))
                found[base] = target
            if info.filename.startswith("org/springframework/boot/loader/") and not info.is_dir():
                loader.append((info.filename, z.read(info)))
    missing = set(want) - set(found)
    if missing:
        sys.exit("missing " + " ".join(sorted(missing)))
    spring = ":".join(str(found[n]) for n in (
        "spring-context-7.1.0.jar", "spring-beans-7.1.0.jar", "spring-core-7.1.0.jar",
        "spring-expression-7.1.0.jar", "spring-aop-7.1.0.jar", "commons-logging-1.4.0.jar",
    ))
    spring_blobs = [(n, found[n].read_bytes()) for n in found]

    def java(rel, text):
        path = src / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def hidden(name, loaded="java.lang.Void"):
        pkg, simple = name.rsplit(".", 1)
        java(pkg.replace(".", "/") + "/" + simple + ".java",
             "package %s;\npublic class %s {\n%s}\n" % (pkg, simple, CLINIT % loaded))

    for name in (
        "rev.r12.BigRes", "rev.r12.NulRes", "rev.r12.Small", "rev.r12.UniEsc",
        "rev.r12.VerClazz", "rev.r12.DepClazz", "rev.r12.Nest", "rev.r12.Split",
        "rev.r12.DepTxt", "rev.r12.SvcProv", "rev.r12.AnnHid", "rev.r12.StrDef",
        "rev.r12.XmlEnt", "rev.r12.B64",
    ):
        hidden(name)
    # A legal Java identifier whose letter is not ASCII. The resource
    # that names it is UTF-8 text.
    java("rev/r12/Hïd.java", "package rev.r12;\npublic class Hïd {\n%s}\n" % (CLINIT % "java.lang.Void"))

    java("rev/r12/Drive.java", r'''package rev.r12;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Properties;
public class Drive {
    public static void main(String[] args) throws Exception {
        switch (args[0]) {
        case "factories" -> factories();
        case "utf" -> {
            byte[] b = Drive.class.getResourceAsStream("name.txt").readAllBytes();
            String n = new String(b, StandardCharsets.UTF_8).trim();
            System.out.println("utf-name=" + n);
            Class.forName(n);
            System.out.println("utf=ok");
        }
        case "ver" -> define("META-INF/versions/21/rev/r12/VerClazz.clazz", "rev.r12.VerClazz", "ver");
        case "depclazz" -> define("rev/r12/DepClazz.dat", "rev.r12.DepClazz", "depclazz");
        case "nest" -> {
            byte[] body = nestBytes();
            defineBytes("rev.r12.Nest", body, "nest");
        }
        case "split" -> {
            String a = "rev.r12.Spl";
            String b = "it";
            Class.forName(a + b);
            System.out.println("split=ok");
        }
        case "deptxt" -> {
            Opener.go();
            System.out.println("deptxt=ok");
        }
        case "svc" -> {
            for (Object o : java.util.ServiceLoader.load(Marker.class)) System.out.println("svc=" + o.getClass().getName());
        }
        case "ann" -> {
            Gate g = AppAnn.class.getAnnotation(Gate.class);
            Class.forName(g.value().getName());
            System.out.println("ann=ok");
        }
        case "str" -> {
            String n = AppStr.class.getAnnotation(StrAnn.class).value();
            System.out.println("str-name=" + n);
            Class.forName(n);
            System.out.println("str=ok");
        }
        case "b64" -> {
            byte[] raw = java.util.Base64.getDecoder().decode(Drive.class.getResourceAsStream("name.b64").readAllBytes());
            String n = new String(raw, StandardCharsets.UTF_8).trim();
            System.out.println("b64-name=" + n);
            Class.forName(n);
            System.out.println("b64=ok");
        }
        case "props" -> {
            var in = Drive.class.getResourceAsStream("app.properties");
            var p = new Properties();
            p.load(in);
            String n = p.getProperty("hidden");
            System.out.println("props-name=" + n);
            Class.forName(n);
            System.out.println("props=ok");
        }
        case "xml" -> xml();
        default -> throw new IllegalArgumentException(args[0]);
        }
    }
    static void factories() throws Exception {
        Class<?> sfl = Class.forName("org.springframework.core.io.support.SpringFactoriesLoader");
        Class<?> type = Class.forName("org.springframework.context.ApplicationContextInitializer");
        List<String> names = new ArrayList<>();
        try {
            Method m = sfl.getMethod("loadFactoryNames", Class.class, ClassLoader.class);
            for (Object n : (List<?>) m.invoke(null, type, Drive.class.getClassLoader())) names.add(n.toString());
        } catch (NoSuchMethodException e) {
            Object loader = sfl.getMethod("forDefaultResourceLocation", ClassLoader.class)
                .invoke(null, Drive.class.getClassLoader());
            for (Object c : (List<?>) loader.getClass().getMethod("load", Class.class).invoke(loader, type))
                names.add(((Class<?>) c).getName());
        }
        System.out.println("factories=" + names);
        for (String n : names) {
            try {
                Class.forName(n);
                System.out.println("init " + n + " ok");
            } catch (Throwable t) {
                System.out.println("init " + n + " ERR " + t.getClass().getName());
                for (Throwable c = t; c.getCause() != null; ) {
                    c = c.getCause();
                    System.out.println("cause " + c.getClass().getName() + " " + c.getMessage());
                }
            }
        }
    }
    static void define(String resource, String name, String tag) throws Exception {
        var in = Drive.class.getResourceAsStream(resource);
        if (in == null) { System.out.println(tag + "=missing-resource"); return; }
        defineBytes(name, in.readAllBytes(), tag);
    }
    static void defineBytes(String name, byte[] b, String tag) throws Exception {
        Class<?> c = new CL().defineClass(name, b, 0, b.length);
        System.out.println(tag + "=" + c.getName());
    }
    static byte[] nestBytes() throws Exception {
        var in = Drive.class.getResourceAsStream("inner.jar");
        if (in == null) { System.out.println("nest=missing-jar"); return new byte[0]; }
        var jin = new java.util.jar.JarInputStream(in);
        for (java.util.jar.JarEntry e; (e = jin.getNextJarEntry()) != null; ) {
            if (e.getName().equals("rev/r12/Nest.class")) return jin.readAllBytes();
        }
        System.out.println("nest=missing-entry");
        return new byte[0];
    }
    static void xml() throws Exception {
        Class<?> ctx = Class.forName("org.springframework.context.support.GenericXmlApplicationContext");
        Object c = ctx.getConstructor().newInstance();
        try {
            ctx.getMethod("load", String[].class).invoke(c, (Object) new String[] {"beans.xml"});
            ctx.getMethod("refresh").invoke(c);
            System.out.println("xml=refreshed");
        } catch (Throwable t) {
            System.out.println("xml=ERR " + t.getClass().getName());
            for (Throwable x = t; x != null; x = x.getCause())
                System.out.println("cause " + x.getClass().getName() + " " + x.getMessage());
        }
    }
    public static class CL extends ClassLoader {
        public Class<?> defineClass(String n, byte[] b, int off, int len) { return super.defineClass(n, b, off, len); }
    }
}
''')
    java("rev/r12/Opener.java", r'''package rev.r12;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
public class Opener {
    public static void go() throws Exception {
        var in = new BufferedReader(new InputStreamReader(Opener.class.getResourceAsStream("hidden.txt"), StandardCharsets.UTF_8));
        String n = in.readLine();
        System.out.println("deptxt-name=" + n);
        Class.forName(n);
    }
}
''')
    java("rev/r12/Marker.java", "package rev.r12;\npublic interface Marker {}\n")
    java("rev/r12/SvcProv.java", "package rev.r12;\npublic class SvcProv implements Marker {\n    public SvcProv() {}\n%s}\n" % (CLINIT % "java.lang.Void"))
    java("rev/r12/Gate.java", "package rev.r12;\nimport java.lang.annotation.*;\n@Retention(RetentionPolicy.RUNTIME)\npublic @interface Gate { Class<?> value() default AnnHid.class; }\n")
    java("rev/r12/AppAnn.java", "package rev.r12;\n@Gate public class AppAnn {}\n")
    java("rev/r12/StrAnn.java", 'package rev.r12;\nimport java.lang.annotation.*;\n@Retention(RetentionPolicy.RUNTIME)\npublic @interface StrAnn { String value() default "rev.r12.StrDef"; }\n')
    java("rev/r12/AppStr.java", "package rev.r12;\n@StrAnn public class AppStr {}\n")

    compile_all(src, classes, "")
    # Gate and the annotations reference the hidden classes. Compile the
    # drivers first, then the annotations against the hidden classes.
    # compile_all compiled everything together; Gate's default needs AnnHid
    # on the compilation classpath, which javac has because they share a
    # compilation. Done.

    utf_name = "rev.r12.Hïd".encode("utf-8")
    big = b"# pad\n" * ((8 << 20) // 6) + b"org.springframework.context.ApplicationContextInitializer=rev.r12.BigRes\n"
    assert len(big) > 8 << 20
    nul = b"#\x00 comment\norg.springframework.context.ApplicationContextInitializer=rev.r12.NulRes\n"
    small = b"org.springframework.context.ApplicationContextInitializer=rev.r12.Small\n"
    uni = b"org.springframework.context.ApplicationContextInitializer=rev.r12.Uni\\u0045sc\n"
    # UniEsc is the class. \u0045 is 'E', so the decoded name is rev.r12.UniEsc.
    props = b"hidden=rev.r12.B64\\u0000\n"  # placeholder, replaced below
    props = "hidden=rev.r12.H\\u00efd\n".encode("ascii")
    # That decodes to rev.r12.Hïd, the same class as the UTF-8 case.

    def dep_jar(name, entries, manifest="Manifest-Version: 1.0\n"):
        path = jars / name
        write_zip(path, entries, manifest)
        return path

    def boot(name, start, app_entries, deps):
        entries = [(n, d, False) for n, d in loader]
        for n, d in app_entries:
            entries.append(("BOOT-INF/classes/" + n, d, False))
        for dep_name, blob in deps:
            entries.append(("BOOT-INF/lib/" + dep_name, blob, True))
        for jar_name, blob in spring_blobs:
            entries.append(("BOOT-INF/lib/" + jar_name, blob, True))
        manifest = (
            "Manifest-Version: 1.0\n"
            "Main-Class: org.springframework.boot.loader.launch.JarLauncher\n"
            "Start-Class: %s\n"
            "Spring-Boot-Version: 4.2.0\n"
            "Spring-Boot-Classes: BOOT-INF/classes/\n"
            "Spring-Boot-Lib: BOOT-INF/lib/\n" % start
        )
        path = jars / name
        write_zip(path, entries, manifest, directories=True)
        return path

    def app_class(name):
        return (name + ".class", class_bytes(classes, name))

    lines = []

    def record(title, jar, extra, cmd, interesting):
        rep_path = reports / (title + ".json")
        rep = sweep(jar, extra, rep_path)
        code, out = run(cmd, timeout=120)
        kept = rep.get("kept_library_classes") or []
        block = ["## " + title + " java=" + str(code)]
        for ln in out.splitlines():
            if any(s in ln for s in ("=", "ERR", "cause", "Exception", "rev.r12", "Loaded rev")):
                if ln.startswith("[Loaded ") and "rev.r12" not in ln and "java.lang.Void" not in ln:
                    continue
                block.append(ln)
        block.append("kept=" + " ".join(kept))
        for cls in interesting:
            hits = prims(rep, cls, "forName")
            block.append("prims " + cls + "=" + (" | ".join(fmt(p) for p in hits) or "NONE"))
        # Any open Class.forName or defineClass in the driver.
        for p in prims(rep, needle="forName") + prims(rep, needle="defineClass") + prims(rep, needle="ServiceLoader") + prims(rep, needle="getResource"):
            if (p.get("class") or "").startswith("rev/r12/Drive") or (p.get("class") or "").startswith("rev/r12/Opener"):
                block.append("driver " + fmt(p))
        parts = [p for p in (rep.get("participants") or []) if "rev/r12" in (p.get("class") or "")]
        for p in parts:
            block.append("part %s kind=%s via=%s" % (p.get("class"), p.get("kind"), p.get("via")))
        text = "\n".join(block)
        lines.append(text)
        print(text)
        print("---")

    drive = app_class("rev/r12/Drive")
    cl = app_class("rev/r12/Drive$CL")

    # Control: a short factories file. Must be kept.
    small_dep = dep_jar("small-dep.jar", [("rev/r12/Small.class", class_bytes(classes, "rev/r12/Small"), False)])
    record(
        "small",
        boot("small.jar", "rev.r12.Drive", [drive, cl, ("META-INF/spring.factories", small)], [("small-dep.jar", small_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "small.jar"), "factories"],
        ["rev/r12/Small"],
    )

    big_dep = dep_jar("big-dep.jar", [("rev/r12/BigRes.class", class_bytes(classes, "rev/r12/BigRes"), False)])
    record(
        "big",
        boot("big.jar", "rev.r12.Drive", [drive, cl, ("META-INF/spring.factories", big)], [("big-dep.jar", big_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "big.jar"), "factories"],
        ["rev/r12/BigRes"],
    )

    nul_dep = dep_jar("nul-dep.jar", [("rev/r12/NulRes.class", class_bytes(classes, "rev/r12/NulRes"), False)])
    record(
        "nul",
        boot("nul.jar", "rev.r12.Drive", [drive, cl, ("META-INF/spring.factories", nul)], [("nul-dep.jar", nul_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "nul.jar"), "factories"],
        ["rev/r12/NulRes"],
    )

    uni_dep = dep_jar("uni-dep.jar", [("rev/r12/UniEsc.class", class_bytes(classes, "rev/r12/UniEsc"), False)])
    record(
        "uni",
        boot("uni.jar", "rev.r12.Drive", [drive, cl, ("META-INF/spring.factories", uni)], [("uni-dep.jar", uni_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "uni.jar"), "factories"],
        ["rev/r12/UniEsc"],
    )

    # UTF-8 text names a class whose simple name is not ASCII.
    hid = "rev/r12/Hïd"
    utf_dep = dep_jar("utf-dep.jar", [(hid + ".class", class_bytes(classes, hid), False)])
    record(
        "utf",
        boot("utf.jar", "rev.r12.Drive", [drive, cl, ("name.txt", utf_name + b"\n")], [("utf-dep.jar", utf_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "utf.jar"), "utf"],
        [hid],
    )

    # Properties unicode escape of the same class, read by Properties.load.
    record(
        "props",
        boot("props.jar", "rev.r12.Drive", [drive, cl, ("app.properties", props)], [("utf-dep.jar", utf_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "props.jar"), "props"],
        [hid],
    )

    # Versioned class file under a name other than .class, in a dependency.
    ver_dep = dep_jar(
        "ver-dep.jar",
        [("META-INF/versions/21/rev/r12/VerClazz.clazz", class_bytes(classes, "rev/r12/VerClazz"), False)],
        "Manifest-Version: 1.0\nMulti-Release: true\n",
    )
    record(
        "verclazz",
        boot("ver.jar", "rev.r12.Drive", [drive, cl], [("ver-dep.jar", ver_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "ver.jar"), "ver"],
        ["rev/r12/VerClazz"],
    )

    # Unversioned class file under another name in a dependency. The
    # driver names it with a constant. This must be reported.
    depclazz = dep_jar("depclazz-dep.jar", [("rev/r12/DepClazz.dat", class_bytes(classes, "rev/r12/DepClazz"), False)])
    record(
        "depclazz",
        boot("depclazz.jar", "rev.r12.Drive", [drive, cl], [("depclazz-dep.jar", depclazz.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "depclazz.jar"), "depclazz"],
        ["rev/r12/DepClazz"],
    )

    # A plain jar nested inside a dependency. The driver reads the entry.
    inner = jars / "inner-only.jar"
    write_zip(inner, [("rev/r12/Nest.class", class_bytes(classes, "rev/r12/Nest"), False)])
    nest_dep = dep_jar("nest-dep.jar", [("inner.jar", inner.read_bytes(), True)])
    record(
        "nest",
        boot("nest.jar", "rev.r12.Drive", [drive, cl], [("nest-dep.jar", nest_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "nest.jar"), "nest"],
        ["rev/r12/Nest"],
    )

    # A name joined from two constants. The loading call must be open.
    split_dep = dep_jar("split-dep.jar", [("rev/r12/Split.class", class_bytes(classes, "rev/r12/Split"), False)])
    record(
        "split",
        boot("split.jar", "rev.r12.Drive", [drive, cl], [("split-dep.jar", split_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "split.jar"), "split"],
        ["rev/r12/Split"],
    )

    # A dependency's own text file, not a Spring registration file.
    txt_dep = dep_jar("txt-dep.jar", [
        ("rev/r12/Opener.class", class_bytes(classes, "rev/r12/Opener"), False),
        ("rev/r12/DepTxt.class", class_bytes(classes, "rev/r12/DepTxt"), False),
        ("rev/r12/hidden.txt", b"rev.r12.DepTxt\n", False),
    ])
    record(
        "deptxt",
        boot("deptxt.jar", "rev.r12.Drive", [drive, cl], [("txt-dep.jar", txt_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "deptxt.jar"), "deptxt"],
        ["rev/r12/DepTxt", "rev/r12/Opener"],
    )

    # META-INF/services in a dependency. Named limit.
    svc_dep = dep_jar("svc-dep.jar", [
        ("rev/r12/Marker.class", class_bytes(classes, "rev/r12/Marker"), False),
        ("rev/r12/SvcProv.class", class_bytes(classes, "rev/r12/SvcProv"), False),
        ("META-INF/services/rev.r12.Marker", b"rev.r12.SvcProv\n", False),
    ])
    record(
        "svc",
        boot("svc.jar", "rev.r12.Drive", [drive, cl, app_class("rev/r12/Marker")], [("svc-dep.jar", svc_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "svc.jar"), "svc"],
        ["rev/r12/SvcProv"],
    )

    # Annotation default that lives on a dependency annotation.
    ann_dep = dep_jar("ann-dep.jar", [
        ("rev/r12/Gate.class", class_bytes(classes, "rev/r12/Gate"), False),
        ("rev/r12/AnnHid.class", class_bytes(classes, "rev/r12/AnnHid"), False),
    ])
    record(
        "ann",
        boot("ann.jar", "rev.r12.Drive", [drive, cl, app_class("rev/r12/AppAnn")], [("ann-dep.jar", ann_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "ann.jar"), "ann"],
        ["rev/r12/AnnHid"],
    )

    # String annotation default naming a dependency class.
    str_dep = dep_jar("str-dep.jar", [
        ("rev/r12/StrAnn.class", class_bytes(classes, "rev/r12/StrAnn"), False),
        ("rev/r12/StrDef.class", class_bytes(classes, "rev/r12/StrDef"), False),
    ])
    record(
        "str",
        boot("str.jar", "rev.r12.Drive", [drive, cl, app_class("rev/r12/AppStr")], [("str-dep.jar", str_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "str.jar"), "str"],
        ["rev/r12/StrDef"],
    )

    # Base64. The loading forName must be open.
    b64 = dep_jar("b64-dep.jar", [("rev/r12/B64.class", class_bytes(classes, "rev/r12/B64"), False)])
    record(
        "b64",
        boot("b64.jar", "rev.r12.Drive", [drive, cl, ("name.b64", b"cmV2LnIxMi5CNjQ=\n")], [("b64-dep.jar", b64.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "b64.jar"), "b64"],
        ["rev/r12/B64"],
    )

    # XML character reference. The literal name rev.r12.XmlEnt is not a token.
    xml = (
        b'<?xml version="1.0"?>\n'
        b'<beans xmlns="http://www.springframework.org/schema/beans"\n'
        b'       xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"\n'
        b'       xsi:schemaLocation="http://www.springframework.org/schema/beans https://www.springframework.org/schema/beans/spring-beans.xsd">\n'
        b'  <bean class="rev.r12.Xml&#69;nt"/>\n'
        b'</beans>\n'
    )
    xml_dep = dep_jar("xml-dep.jar", [("rev/r12/XmlEnt.class", class_bytes(classes, "rev/r12/XmlEnt"), False)])
    record(
        "xml",
        boot("xml.jar", "rev.r12.Drive", [drive, cl, ("beans.xml", xml)], [("xml-dep.jar", xml_dep.read_bytes())]),
        [],
        [JAVA, "-jar", str(jars / "xml.jar"), "xml"],
        ["rev/r12/XmlEnt"],
    )

    # Line numbers of the hidden initialisers.
    lines.append("## javap")
    for cls in ("rev.r12.BigRes", "rev.r12.NulRes", "rev.r12.VerClazz", "rev.r12.Nest", "rev.r12.Hïd", "rev.r12.UniEsc", "rev.r12.DepTxt", "rev.r12.SvcProv"):
        lines.append(cls + " " + str(javap_line(classes, cls.replace(".", "/"), "forName")))
    text = "\n".join(lines) + "\n"
    (dest / "attack.txt").write_text(text)
    repo_out = Path("/Users/marcelo/work/github.com/marcelocantos/jago/docs/reviews/T4-round12/out")
    repo_out.mkdir(parents=True, exist_ok=True)
    (repo_out / "attack.txt").write_text(text)
    print("ATTACK DONE", dest)


if __name__ == "__main__":
    main()
