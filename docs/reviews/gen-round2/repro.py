# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
import hashlib
import os
import shutil

from probe import BASE, BIN, CP, ENV, JAR, RAW, WORK, build, digest_tree, qs, read, run, save

ds = read(WORK / "provisional/decisions.yaml")["decisions"]
base = read(WORK / "provisional/jago.yaml")
m = dict(base, jar="input.jar", source_roots=["src"], facts="facts", classpath_file="classpath.txt")
for name, env in [("relocated-a", ENV), ("relocated-b", dict(ENV, HOME=str(WORK / "alt-home"),
                    TMPDIR=str(WORK / "alt-tmp"), TZ="Pacific/Honolulu", LANG="C"))]:
    p = WORK / name
    p.mkdir(exist_ok=True)
    shutil.copyfile(JAR, p / "input.jar")
    shutil.copyfile(CP, p / "classpath.txt")
    shutil.copytree(BASE / "src/main/java", p / "src")
    shutil.copytree(WORK / "facts", p / "facts")
    if name.endswith("-b"):
        for f in p.rglob("*"):
            os.utime(f, (1000000000, 1000000000))
    env = dict(env, GOPATH=run(["go", "env", "GOPATH"]).stdout.strip())
    build(name, m, ds, True, env)
    identity = run([p / "out/bin/review", "--jago.identity"], env=env).stdout.strip()
    plan = hashlib.sha256((p / "plan.json").read_bytes()).hexdigest()
    run([BIN, "wiringcheck", "-provisional", "-bin", p / "out/bin/review", "-o", p / "wiring-report.json",
         "jago.yaml", "facts/default.json"], cwd=p, env=env, check=False, tag=name+"-wiring")
    files = digest_tree(p / "out")
    save(RAW / (name + "-comparison.json"), {"files": files, "plan": plan, "identity": identity,
         "report": hashlib.sha256((p / "wiring-report.json").read_bytes()).hexdigest()})
    save(RAW / (name + "-wiring.json"), read(p / "wiring-report.json"))
