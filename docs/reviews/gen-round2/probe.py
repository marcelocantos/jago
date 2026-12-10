# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Run from the frozen checkout. Arguments: existing scratch directory, case group."""
import hashlib
import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path.cwd()
WORK = Path(sys.argv[1]).resolve()
RAW = WORK / "logs"
BIN = WORK / "jago"
JAVA = subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()
ENV = dict(os.environ, GOWORK="off", GOCACHE=str(WORK / "gocache"),
           JAVA_HOME=JAVA, JAGO_JAVA_HOME=JAVA, TMPDIR=str(WORK / "tmp"))
BASE = WORK / "app"
JAR = BASE / "build/libs/reviewapp-1.0.jar"
CP = BASE / "build/classpath.txt"
LOG = RAW / "commands.jsonl"


def save(path, value):
    path.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n")


def read(path):
    return json.loads(path.read_text())


def run(args, *, cwd=WORK, env=ENV, check=True, tag=None):
    p = subprocess.run(list(map(str, args)), cwd=cwd, env=env, capture_output=True, text=True)
    with LOG.open("a") as f:
        f.write(json.dumps(dict(argv=list(map(str, args)), cwd=str(cwd), status=p.returncode,
                                case=tag, stderr=p.stderr[-650:])) + "\n")
    if check and p.returncode:
        raise RuntimeError(f"{args}: {p.stderr[-2500:]}")
    return p


def inputs(name, app, facts, jar=None):
    return {"name": "review", "jar": str(jar or app / "build/libs/reviewapp-1.0.jar"),
            "source_roots": [str(app / "src/main/java")], "classpath_file": str(CP),
            "release": "17", "external_code": ["none"],
            "reference_configs": [{"name": "default", "args": ["--server.port=0"]}],
            "facts": str(facts), "decisions": "decisions.yaml", "output": "out",
            "go_module": "example.com/review"}


def build(case, manifest, decisions=(), provisional=False, env=ENV):
    d = WORK / case
    d.mkdir(exist_ok=True)
    save(d / "jago.yaml", manifest)
    save(d / "decisions.yaml", {"schema": 1, "decisions": decisions})
    args = [BIN, "build"]
    if provisional:
        args += ["-provisional"]
    p = run(args + ["-plan", d / "plan.json", d / "jago.yaml"], cwd=d, check=False, env=env, tag=case)
    plan = read(d / "plan.json") if (d / "plan.json").exists() else {}
    row = {"status": p.returncode, "stderr": p.stderr, "stdout": p.stdout if p.returncode != 3 else "(see plan)",
           "plan": plan, "output_exists": (d / "out").exists(), "input_decisions": decisions}
    save(RAW / (case + ".json"), row)
    print(case, p.returncode, [q["id"] for q in plan.get("questions") or []], flush=True)
    return plan


def decision(q, kind="keep-on-java", answer=None):
    d = {k: q[k] for k in ("id", "fingerprint")}
    d.update(kind=kind, by="Round Two", reason="Independent review fixture")
    if answer is not None:
        d["answer"] = answer
    return d


def qs(plan):
    return {q["id"]: q for q in plan.get("questions") or []}


def witness(tag, app, jar):
    d = WORK / (tag + "-facts")
    d.mkdir(exist_ok=True)
    run([BIN, "witness", "-config", "default", "-work", WORK / (tag + "-witness"), "-timeout", "12m",
         "-o", d / "default.json", jar, "--server.port=0"], tag=tag)
    return inputs(tag, app, d, jar)


def variant(name, edits=(), omit=(), additions=None):
    p = WORK / ("src-" + name)
    if not p.exists():
        shutil.copytree(BASE, p, ignore=shutil.ignore_patterns("build", ".gradle"))
    src = p / "src/main"
    for file in omit:
        (src / file).unlink(missing_ok=True)
    for file, before, after in edits:
        path = src / file
        original = path.read_text()
        if before not in original:
            raise ValueError(f"{name}: missing {before}")
        path.write_text(original.replace(before, after))
    for file, value in (additions or {}).items():
        dest = src / file
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_text(value)
    run(["gradle", "-q", "--offline", "--max-workers=2", "-g", WORK / "gradle", "-p", p,
         "bootJar", "printClasspath"], tag=name)
    return witness(name, p, p / "build/libs/reviewapp-1.0.jar")


def digest_tree(d):
    return {str(p.relative_to(d)): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in sorted(d.rglob("*")) if p.is_file()}


JAVA_DIR = "java/review/"
COND = "condition:review.config.ShoutCondition"
LOAD = "op:GET /load"
NOTICE = "op:GET /notice"
REG = "participant:review.config.StampRegistrar"
KEY = "key:review.greeting"
SINGLE = "region:single-point"
BASE_MANIFEST = inputs("original", BASE, WORK / "facts")


def original():
    initial = qs(build("original-open", BASE_MANIFEST))
    keeps = [decision(q) for k, q in initial.items() if k.startswith("op:")]
    condition = decision(initial[COND], "assertion", {"holds": True})
    build("original-keeps", BASE_MANIFEST, keeps)
    for kind in ["lower-lane", "replacement", "assertion"]:
        ds = [dict(d, kind=kind) if d["id"] == NOTICE else d for d in keeps]
        build("operation-" + kind, BASE_MANIFEST, ds)
    build("duplicate", BASE_MANIFEST, keeps + keeps[:1])
    build("copied-fingerprint", BASE_MANIFEST,
          [dict(d, fingerprint=initial[NOTICE]["fingerprint"]) if d["id"] == LOAD else d for d in keeps])
    build("condition-keep", BASE_MANIFEST, keeps + [decision(initial[COND])])
    build("no-evidence", BASE_MANIFEST, keeps + [condition])
    q2 = qs(build("registrar-open", BASE_MANIFEST, keeps + [condition], True))
    participant = initial.get(REG) or q2[REG]
    build("registrar-keep", BASE_MANIFEST, keeps + [condition, decision(participant)], True)
    ds = keeps + [condition, decision(participant, "assertion", {"holds": True})]
    placeholders = [decision({"id": KEY, "fingerprint": "deadbeef"}, "constrain",
                             {"allowed": ["Hello", "FromEnv", "FromProfile", "FromArg", "FromFile"]}),
                    decision({"id": SINGLE, "fingerprint": "deadbeef"}, "constrain", {"config": "default"})]
    keys = qs(build("wrong-constrain", BASE_MANIFEST, ds + placeholders, True))
    for d in placeholders:
        d["fingerprint"] = keys[d["id"]]["fingerprint"]
    normal = ds + placeholders[:1]
    build("provisional", BASE_MANIFEST, normal, True)
    build("single-point", BASE_MANIFEST, ds + placeholders, True)
    home = WORK / "alt-home"
    tmp = WORK / "alt-tmp"
    home.mkdir(exist_ok=True)
    tmp.mkdir(exist_ok=True)
    env = dict(ENV, HOME=str(home), TMPDIR=str(tmp), TZ="Pacific/Honolulu", LANG="C",
               GOPATH=subprocess.check_output(["go", "env", "GOPATH"], env=ENV, text=True).strip())
    build("provisional-relocated", BASE_MANIFEST, normal, True, env)
    build("provisional-reordered", BASE_MANIFEST, list(reversed(normal)), True)
    for name in ["provisional", "provisional-relocated", "provisional-reordered", "single-point"]:
        path = WORK / name
        save(RAW / (name + "-hashes.json"), digest_tree(path / "out"))
    build("repeated-open", BASE_MANIFEST, env=env)


def fingerprints():
    original_q = qs(read(RAW / "original-open.json")["plan"])
    keeps = [decision(q) for k, q in original_q.items() if k.startswith("op:")]
    ds = keeps + [decision(original_q[COND], "assertion", {"holds": True})]
    edits = {
        "concat": ("web/LoadController.java", "java.lang.", "java.util."),
        "notice": ("web/NoticeController.java", "fallback-notice", "revised-notice"),
        "unrelated": ("config/HiddenToken.java", '"hidden"', '"revised-hidden"'),
        "condition": ("config/ShoutCondition.java", '"true"', '"TRUE"'),
        "comment": ("config/ShoutCondition.java", "public class", "// review note\npublic class"),
    }
    for name, (file, before, after) in edits.items():
        m = variant(name, [(JAVA_DIR + file, before, after)])
        build("fingerprint-" + name, m, ds, True)


if __name__ == "__main__":
    {"original": original, "fingerprints": fingerprints}[sys.argv[2]]()
