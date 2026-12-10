# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Independent Spring fixtures, compiled and witnessed once per revision."""
import shutil
from pathlib import Path

from live import java, serve
from probe import (BASE, BIN, COND, CP, ENV, JAVA, JAVA_DIR, RAW, ROOT, WORK, build, decision,
                   inputs, qs, read, run, save, variant, witness)

HERE = Path(__file__).resolve().parent
PREFIX = "package review.web;\n"
ANNOTATION = """@java.lang.annotation.Retention(java.lang.annotation.RetentionPolicy.RUNTIME)
@interface Note { String value(); }
"""


def mvc():
    omissions = [JAVA_DIR + path for path in ["config/ImportConfig.java", "web/ExtraController.java",
                                               "config/ReviewConfig.java", "config/ShoutCondition.java"]]
    service = (BASE / "src/main/java/review/service/PingService.java").read_text()
    service = service.replace(", Mark mark)", ")").replace("this.mark = mark;", "").replace(
        "private final Mark mark;", "").replace('name + mark.text()', 'name + "!"')
    additions = {JAVA_DIR + "service/PingService.java": service,
                 JAVA_DIR + "config/MvcStamp.java": (HERE / "MvcStamp.java").read_text()}
    m = variant("mvc", omit=omissions, additions=additions)
    questions = qs(build("mvc-open", m))
    keeps = [decision(q) for k, q in questions.items() if k.startswith("op:") and "ping" not in k]
    build("mvc-resolved", m, keeps)
    serve("mvc-java", java(m["jar"]))
    app = WORK / "mvc-resolved/out/bin/review"
    if app.exists():
        serve("mvc-go", [app])
        p = run([BIN, "wiringcheck", "-bin", app, "-o", RAW / "mvc-wiring.json",
                 WORK / "mvc-resolved/jago.yaml", WORK / "mvc-facts/default.json"], check=False, tag="mvc-wiring")
        (RAW / "mvc-wiring.txt").write_text(p.stdout + p.stderr)


def additions(word):
    rows = {
        "Default": ("implements DefaultLabel", 'return label();',
                    'interface DefaultLabel { default String label(){ return "WORD"; } }'),
        "Static": ("", 'return StaticLabel.text;',
                   'class StaticLabel { static String text; static { text = "WORD"; } }'),
        "Lambda": ("", 'java.util.function.Supplier<String> f = () -> "WORD"; return f.get();', ''),
        "Enum": ("", 'return LabelEnum.ITEM.text;',
                 'enum LabelEnum { ITEM("WORD"); final String text; LabelEnum(String t){text=t;} }'),
        "Meta": ("", 'return Level.class.getAnnotation(Note.class).value();',
                 ANNOTATION + '@Note("WORD") @interface Level {}'),
        "Super": ("extends BaseLabel", 'return BaseLabel.class.getAnnotation(SuperNote.class).value();',
                  ANNOTATION.replace("Note", "SuperNote") + '@SuperNote("WORD") class BaseLabel {}'),
        "Bound": ("", 'return GenericLabel.class.getTypeParameters()[0].getBounds()[0].getTypeName();',
                  'class GenericLabel<T extends ' + ("Number" if word == "before" else "CharSequence") + '> {}'),
        "Dependency": ("", 'return external.Library.label();', ''),
        "Unused": ("", 'return "same";', ''),
    }
    files = {"resources/messages.properties": "review.notice=" + word + "\n"}
    for tag, (supers, body, helpers) in rows.items():
        unused = "private int unused;" if tag == "Unused" and word == "after" else ""
        cls = f"""{PREFIX}
import org.springframework.web.bind.annotation.*;
@RestController
public class {tag}Controller {supers} {{
    {unused}
    @GetMapping("/{tag.lower()}")
    public String get(@RequestParam(defaultValue="String") String name) throws Exception {{
        Class.forName("java.lang." + name);
        {body}
    }}
}}
{helpers}
"""
        files[JAVA_DIR + f"web/{tag}Controller.java"] = cls.replace("WORD", word)
    return rows, files


def revisions():
    baseline = None
    for word in ("before", "after"):
        app = WORK / ("novel-" + word)
        shutil.copytree(BASE, app, ignore=shutil.ignore_patterns("build", ".gradle"))
        rows, files = additions(word)
        for name, data in files.items():
            (app / "src/main" / name).write_text(data)
        lib = app / "external"
        lib.mkdir()
        src = lib / "Library.java"
        src.write_text(f'package external; public class Library {{ public static String label() {{ return "{word}"; }} }}')
        classes = lib / "classes"
        classes.mkdir()
        run([Path(JAVA) / "bin/javac", "--release", "17", "-d", classes, src])
        run([Path(JAVA) / "bin/jar", "cf", lib / "labels.jar", "-C", classes, "."])
        with (app / "build.gradle").open("a") as f:
            f.write("\ndependencies { implementation files('external/labels.jar') }\n")
        run(["gradle", "-q", "--offline", "--max-workers=2", "-g", WORK / "gradle", "-p", app, "bootJar", "printClasspath"])
        jar = app / "build/libs/reviewapp-1.0.jar"
        m = witness("novel-" + word, app, jar)
        m["classpath_file"] = str(app / "build/classpath.txt")
        plan = build("novel-" + word + "-open", m)
        if baseline is None:
            baseline = [decision(q) for k, q in qs(plan).items() if k.startswith("op:")]
        build("novel-" + word + "-decided", m, baseline)
        serve("novel-" + word, java(jar), paths=["/" + k.lower() for k in rows] + ["/notice"])


if __name__ == "__main__":
    mvc()
    revisions()
