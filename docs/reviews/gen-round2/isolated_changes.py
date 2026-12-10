# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Change one independent input at a time and carry the genuinely older decisions forward."""
import shutil
from pathlib import Path

from extensions import additions
from live import java, serve
from probe import RAW, WORK, build, decision, qs, read, run, save, witness

before, after = WORK / "novel-before", WORK / "novel-after"
original = qs(read(RAW / "novel-before-open.json")["plan"])
decisions = [decision(q) for k, q in original.items() if k.startswith("op:")]
results = {}
for tag in additions("after")[0]:
    label = "only-" + tag.lower()
    p = WORK / label
    shutil.copytree(before, p, ignore=shutil.ignore_patterns("build", ".gradle", "classes"))
    files = ([Path("external/Library.java"), Path("external/labels.jar")] if tag == "Dependency"
             else [Path("src/main/java/review/web") / (tag + "Controller.java")])
    for file in files:
        shutil.copyfile(after / file, p / file)
    run(["gradle", "-q", "--offline", "--max-workers=2", "-p", p, "-g", WORK/"gradle", "bootJar", "printClasspath"])
    jar = p / "build/libs/reviewapp-1.0.jar"
    m = witness(label, p, jar)
    m["classpath_file"] = str(p / "build/classpath.txt")
    plan = build(label+"-decided", m, decisions)
    path = "/" + tag.lower()
    actual = serve(label, java(jar), paths=[path])["http"][path]
    baseline = read(RAW / "http-novel-before.json")["http"][path]
    results[tag] = {"changed_files": list(map(str, files)), "before": baseline["body"], "after": actual["body"],
                    "voided": plan["decisions"]["voided"], "status": actual["status"]}
    save(RAW / "isolated-changes.json", results)
