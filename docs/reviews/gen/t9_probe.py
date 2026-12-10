#!/usr/bin/env python3
"""Independent T9 probes against the review application.

Runs jago. Writes a JSON summary next to itself. Does not import jago.
"""

import hashlib
import json
import os
import shutil
import signal
import socket
import subprocess
import time
import urllib.error
import urllib.request
from pathlib import Path

REPO = Path("/Users/marcelo/work/github.com/marcelocantos/jago")
APP = REPO / "docs/reviews/gen/app"
JAVA = subprocess.check_output(["/usr/libexec/java_home", "-v", "21"], text=True).strip()
ROOT = Path(subprocess.check_output(["scratch-root"], text=True).strip())
BASE = ROOT / "jago-review-gen-t9"
JAGO = BASE / "jago"
JAR = BASE / "build/libs/reviewapp-1.0.jar"
CP = BASE / "build/classpath.txt"
FACTS = BASE / "facts"
SRC = APP / "src/main/java"
RESULTS = []

FP = {
    "condition": "23b41ef8aea52430d5f7e7a354a6aa24269dcd8d3c2e7339d1632979f0e84d8e",
    "extra": "323b012d7afa88aadfa4d0aa96c669e79d052a851d8eafc36179d9433182b14b",
    "load": "05264e1b833a74a7f7d00e63116f011d8d9bc78558cb98a3b6079ab3cbf1b668",
    "notice": "efc842ce85deb45fb2eff0c4b2ad507a04104f22ac088735dfdfaa10ed2a29e7",
}


def log(msg):
    print(msg, flush=True)


def record(name, **kw):
    row = {"name": name, **kw}
    RESULTS.append(row)
    log(f"RESULT {name}: {json.dumps(kw, default=str)[:700]}")
    out = REPO / "docs/reviews/gen/t9-results.json"
    out.write_text(json.dumps(RESULTS, indent=2, default=str) + "\n")
    return row


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def report_bytes(case: str, result: str = "pass") -> bytes:
    passed = 1 if result == "pass" else 0
    failed = 0 if result == "pass" else 1
    body = {
        "result": result,
        "passed": passed,
        "failed": failed,
        "errors": 0,
        "cases": [{"case": case, "result": result}],
    }
    return (json.dumps(body, separators=(",", ":")) + "\n").encode()


def keep(op, fp, reason):
    return f"""- id: {op}
  kind: keep-on-java
  fingerprint: {fp}
  by: reviewer
  reason: {reason}
"""


def base_keeps():
    return (
        "schema: 1\n"
        "decisions:\n"
        + keep("op:GET /extra", FP["extra"], "bean is registered only by a registrar")
        + keep("op:GET /load", FP["load"], "Class.forName of a computed name")
        + keep("op:GET /notice", FP["notice"], "MessageSource is not modelled")
    )


def assertion_block(holds_keys: bool, evidence: str = "") -> str:
    keys = ""
    if holds_keys:
        keys = """    keys:
      review.quiet:
        - "(unset)"
        - "false"
"""
    return f"""- id: condition:review.config.ShoutCondition
  kind: assertion
  fingerprint: {FP["condition"]}
  answer:
    holds: true
{keys}  by: maker
  reason: the witness registered exclaim
{evidence}"""


def constrain_block(fingerprint: str) -> str:
    return f"""- id: key:review.greeting
  kind: constrain
  fingerprint: {fingerprint}
  answer:
    allowed:
      - Hello
      - FromEnv
      - FromProfile
      - FromArg
      - FromFile
  by: reviewer
  reason: values the startup comparison uses
"""


def write_manifest(dirpath: Path, jar: Path, facts: Path, decisions: str, output: Path, args, env=None, sources=None):
    dirpath.mkdir(parents=True, exist_ok=True)
    (dirpath / "decisions.yaml").write_text(decisions)
    arg_lines = "\n".join(f"      - {a}" for a in args)
    env_lines = ""
    if env:
        env_lines = "    env:\n" + "\n".join(f"      {k}: {v}" for k, v in env.items()) + "\n"
    roots = sources if sources is not None else SRC
    text = f"""name: review
jar: {jar}
source_roots:
  - {roots}
classpath_file: {CP}
release: "17"
external_code: [none]
reference_configs:
  - name: default
    args:
{arg_lines}
{env_lines}decisions: decisions.yaml
output: {output}
go_module: example.com/review
facts: {facts}
"""
    (dirpath / "jago.yaml").write_text(text)
    return dirpath / "jago.yaml"


def run_build(manifest: Path, plan: Path, provisional: bool, home: str = "", tmp: str = ""):
    cmd = [str(JAGO), "build", "-plan", str(plan), str(manifest)]
    if provisional:
        cmd.insert(2, "-provisional")
    env = os.environ.copy()
    env["JAVA_HOME"] = JAVA
    env["GOWORK"] = "off"
    if home:
        env["HOME"] = home
    if tmp:
        env["TMPDIR"] = tmp
    proc = subprocess.run(cmd, cwd=REPO, env=env, text=True, capture_output=True)
    plan_doc = None
    if plan.exists():
        plan_doc = json.loads(plan.read_text())
    return proc.returncode, proc.stdout, proc.stderr, plan_doc


def summarise(code, out, err, plan):
    qs = []
    counts = None
    if plan:
        counts = plan.get("decisions")
        for q in plan.get("questions") or []:
            qs.append({
                "id": q.get("id"),
                "refused": q.get("refused"),
                "voided": (q.get("voided_decision") or {}).get("kind"),
                "fingerprint": q.get("fingerprint"),
            })
    digest = ""
    for line in out.splitlines():
        if "digest" in line:
            digest = line.strip()
    return {
        "exit": code,
        "stderr": err.strip()[:800],
        "digest": digest,
        "counts": counts,
        "questions": qs,
    }


def tree_hashes(root: Path):
    out = {}
    if not root.exists():
        return out
    for p in sorted(root.rglob("*")):
        if p.is_file():
            rel = str(p.relative_to(root))
            if rel.startswith("bin/") or rel.startswith("bin" + os.sep):
                continue
            out[rel] = sha256(p.read_bytes())
    return out


def compare_trees(a: Path, b: Path):
    ha, hb = tree_hashes(a), tree_hashes(b)
    only_a = sorted(set(ha) - set(hb))
    only_b = sorted(set(hb) - set(ha))
    differ = sorted(k for k in ha.keys() & hb.keys() if ha[k] != hb[k])
    ba, bb = a / "bin" / "review", b / "bin" / "review"
    bin_same = None
    if ba.exists() and bb.exists():
        bin_same = sha256(ba.read_bytes()) == sha256(bb.read_bytes())
    return {
        "files": len(ha),
        "only_a": only_a,
        "only_b": only_b,
        "differ": differ,
        "bin_same": bin_same,
    }


def rebuild_jar(name: str, mutate):
    proj = BASE / "variants" / name
    if proj.exists():
        shutil.rmtree(proj)
    shutil.copytree(APP, proj, ignore=shutil.ignore_patterns(".gradle", "build"))
    mutate(proj)
    bdir = BASE / "variants" / (name + "-build")
    if bdir.exists():
        shutil.rmtree(bdir)
    cmd = [
        "gradle", "-q", "--no-daemon", "-p", str(proj), "bootJar", "printClasspath",
        "-PreviewBuildDir=" + str(bdir),
        "--project-cache-dir", str(BASE / "gradle-project"),
        "-g", str(BASE / "gradle-home"),
    ]
    env = os.environ.copy()
    env["JAVA_HOME"] = JAVA
    proc = subprocess.run(cmd, cwd=REPO, env=env, text=True, capture_output=True)
    jar = bdir / "libs/reviewapp-1.0.jar"
    if proc.returncode != 0 or not jar.exists():
        raise SystemExit(f"gradle {name} failed\n{proc.stdout}\n{proc.stderr}")
    facts = BASE / "variants" / (name + "-facts")
    facts.mkdir(parents=True, exist_ok=True)
    work = BASE / "variants" / (name + "-witness")
    subprocess.run(
        [str(JAGO), "witness", "-work", str(work), "-config", "default", "-timeout", "4m",
         "-o", str(facts / "default.json"), str(jar), "--server.port=0"],
        cwd=REPO, env={**os.environ, "JAVA_HOME": JAVA}, check=True, text=True, capture_output=True,
    )
    return jar, facts, proj / "src/main/java"


def port_open(port: int) -> bool:
    s = socket.socket()
    s.settimeout(0.3)
    try:
        s.connect(("127.0.0.1", port))
        return True
    except OSError:
        return False
    finally:
        s.close()


def stop_proc(proc: subprocess.Popen):
    if proc.poll() is not None:
        return
    try:
        os.killpg(proc.pid, signal.SIGTERM)
    except ProcessLookupError:
        return
    try:
        proc.wait(timeout=8)
    except subprocess.TimeoutExpired:
        os.killpg(proc.pid, signal.SIGKILL)
        proc.wait(timeout=5)


def run_one(kind: str, cmd: list, env_extra: dict, port: int, log_path: Path):
    env = os.environ.copy()
    env["JAVA_HOME"] = JAVA
    env.update(env_extra)
    log_path.parent.mkdir(parents=True, exist_ok=True)
    logf = open(log_path, "w")
    proc = subprocess.Popen(
        cmd, cwd=log_path.parent, env=env, stdout=logf, stderr=subprocess.STDOUT, start_new_session=True,
    )
    deadline = time.time() + 45
    up = False
    while time.time() < deadline:
        if proc.poll() is not None:
            break
        if port_open(port):
            up = True
            break
        time.sleep(0.25)
    row = {"up": up, "exit": proc.poll()}
    if up:
        url = f"http://127.0.0.1:{port}/ping"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                body = resp.read().decode()
                stamp = resp.headers.get("X-Stamp")
                row.update(status=resp.status, body=body, x_stamp=stamp)
        except urllib.error.HTTPError as e:
            row.update(status=e.code, body=e.read().decode(errors="replace")[:300], x_stamp=e.headers.get("X-Stamp"))
        except Exception as e:
            row["http_error"] = str(e)
    stop_proc(proc)
    logf.close()
    for _ in range(40):
        if not port_open(port):
            break
        time.sleep(0.25)
    text = log_path.read_text(errors="replace")
    row["refused"] = "refusing to start" in text
    row["provisional_banner"] = "PROVISIONAL" in text
    # Keep the refusal line and the last lines, not the whole Spring log.
    lines = [ln for ln in text.splitlines() if "refusing to start" in ln or "APPLICATION FAILED" in ln or "Error" in ln]
    row["notable"] = lines[:8]
    row["log_tail"] = "\n".join(text.splitlines()[-12:])
    return row


def startup_matrix(provisional_bin: Path, bare_bin: Path, single_bin: Path):
    work = BASE / "startup"
    if work.exists():
        shutil.rmtree(work)
    work.mkdir(parents=True)
    port = 19117
    java = ["java", "-jar", str(JAR), f"--server.port={port}"]
    cases = [
        ("baseline", [], {}),
        ("greeting-outside-region", ["--review.greeting=nope"], {}),
        ("unknown-key", ["--review.not-a-key=1"], {}),
        ("profile-hidden", ["--spring.profiles.active=hidden"], {}),
        ("env-relaxed", [], {"REVIEW_GREETING": "FromEnv"}),
        ("profile-extra", ["--spring.profiles.active=extra"], {}),
        ("command-line", ["--review.greeting=FromArg"], {}),
        ("precedence", ["--spring.profiles.active=extra", "--review.greeting=FromArg"], {"REVIEW_GREETING": "FromEnv"}),
        ("quiet-true", [], {"REVIEW_QUIET": "true"}),
    ]
    out = {}
    for name, extra, env in cases:
        log(f"startup {name}")
        jlog = work / f"{name}-java.log"
        glog = work / f"{name}-go.log"
        java_row = run_one("java", java + extra, env, port, jlog)
        go_cmd = [str(provisional_bin), f"--server.port={port}"] + extra
        go_row = run_one("go", go_cmd, env, port, glog)
        out[name] = {"java": java_row, "go": go_row}
    if bare_bin.exists():
        log("startup quiet on assertion without keys")
        out["quiet-true-no-keys"] = {
            "java": run_one("java", java, {"REVIEW_QUIET": "true"}, port, work / "quiet-nokeys-java.log"),
            "go": run_one("go", [str(bare_bin), f"--server.port={port}"], {"REVIEW_QUIET": "true"}, port, work / "quiet-nokeys-go.log"),
        }
    if single_bin.exists():
        log("startup single-point outside region and env")
        out["single-point-outside"] = {
            "go": run_one("go", [str(single_bin), f"--server.port={port}", "--review.greeting=nope"], {}, port, work / "single-outside-go.log"),
        }
        out["single-point-env"] = {
            "go": run_one("go", [str(single_bin), f"--server.port={port}"], {"REVIEW_GREETING": "FromEnv"}, port, work / "single-env-go.log"),
        }
    # Drop log tails from the committed summary if they are huge; keep them, they are short.
    record("startup-matrix", cases=out)


def main():
    log(f"BASE {BASE}")
    # No Go was written for the open build. Recorded by the caller; re-check.
    record("open-build-wrote-nothing", output_exists=(BASE / "out-initial").exists())

    plan_dir = BASE / "probes"
    plan_dir.mkdir(exist_ok=True)

    def probe(name, decisions, provisional=False, jar=JAR, facts=FACTS, args=("--server.port=0",), home="", tmp="", sources=None):
        d = plan_dir / name
        if d.exists():
            shutil.rmtree(d)
        manifest = write_manifest(d, jar, facts, decisions, d / "out", args, sources=sources)
        code, out, err, plan = run_build(manifest, d / "plan.json", provisional, home, tmp)
        row = summarise(code, out, err, plan)
        row["output_files"] = len(tree_hashes(d / "out"))
        # provisional banner in REGION.md
        region = d / "out" / "REGION.md"
        if region.exists():
            text = region.read_text()
            row["provisional_banner"] = "PROVISIONAL" in text
            row["region_has_guard_word"] = "wiring.Guard{" in text
            row["decision_table"] = "\n".join(
                line for line in text.splitlines() if line.startswith("|")
            )[:1500]
        record(name, **row)
        return d, plan

    # Risk-free keep, and each other kind on a whole operation.
    keeps = base_keeps()
    probe("keep-only-condition-open", keeps)

    # Replace the keep for /load. A second entry with the same id is rejected
    # by the loader, which would not test the kind.
    probe(
        "lower-lane-on-load",
        "schema: 1\n"
        "decisions:\n"
        + keep("op:GET /extra", FP["extra"], "registrar")
        + f"""- id: op:GET /load
  kind: lower-lane
  fingerprint: {FP["load"]}
  by: reviewer
  reason: the question lists this risk-free kind
"""
        + keep("op:GET /notice", FP["notice"], "MessageSource"),
    )
    probe(
        "duplicate-id-rejected",
        keeps + keep("op:GET /load", FP["load"], "a second decision for the same id"),
    )
    good = report_bytes("condition:review.config.ShoutCondition")
    good_sum = sha256(good)
    ev = f"""  evidence:
    oracle_report: report.json
    report_sha256: {good_sum}
    reviewer: other-reviewer
"""
    # evidence file is written after the manifest dir exists; do it inside a custom path
    d = plan_dir / "replacement-with-evidence"
    if d.exists():
        shutil.rmtree(d)
    dec = keeps + f"""- id: op:GET /notice
  kind: replacement
  fingerprint: {FP["notice"]}
  answer:
    go: stub
  by: maker
  reason: try a whole-operation replacement
{ev}"""
    # the keeps already contain a keep-on-java for notice, which would duplicate the id.
    # replace that entry.
    dec = (
        "schema: 1\n"
        "decisions:\n"
        + keep("op:GET /extra", FP["extra"], "registrar")
        + keep("op:GET /load", FP["load"], "reflection")
        + f"""- id: op:GET /notice
  kind: replacement
  fingerprint: {FP["notice"]}
  answer:
    go: stub
  by: maker
  reason: whole-operation replacement with a passing report
{ev}"""
    )
    manifest = write_manifest(d, JAR, FACTS, dec, d / "out", ["--server.port=0"])
    (d / "report.json").write_bytes(good)
    code, out, err, plan = run_build(manifest, d / "plan.json", False)
    record("replacement-with-evidence", **summarise(code, out, err, plan))

    d = plan_dir / "assertion-on-operation"
    if d.exists():
        shutil.rmtree(d)
    dec = (
        "schema: 1\n"
        "decisions:\n"
        + keep("op:GET /extra", FP["extra"], "registrar")
        + keep("op:GET /load", FP["load"], "reflection")
        + f"""- id: op:GET /notice
  kind: assertion
  fingerprint: {FP["notice"]}
  answer:
    holds: true
  by: maker
  reason: whole-operation assertion with a passing report
{ev}"""
    )
    manifest = write_manifest(d, JAR, FACTS, dec, d / "out", ["--server.port=0"])
    (d / "report.json").write_bytes(good)
    code, out, err, plan = run_build(manifest, d / "plan.json", False)
    record("assertion-on-operation", **summarise(code, out, err, plan))

    # Condition keep-on-java, then assertion cheats.
    probe(
        "condition-keep-on-java",
        keeps + f"""- id: condition:review.config.ShoutCondition
  kind: keep-on-java
  fingerprint: {FP["condition"]}
  by: reviewer
  reason: the question lists this kind
""",
    )

    probe("assertion-no-evidence", keeps + assertion_block(True))

    d = plan_dir / "assertion-author-reviews"
    if d.exists():
        shutil.rmtree(d)
    author_ev = f"""  evidence:
    oracle_report: report.json
    report_sha256: {good_sum}
    reviewer: maker
"""
    manifest = write_manifest(d, JAR, FACTS, keeps + assertion_block(True, author_ev), d / "out", ["--server.port=0"])
    (d / "report.json").write_bytes(good)
    code, out, err, plan = run_build(manifest, d / "plan.json", False)
    record("assertion-author-reviews", **summarise(code, out, err, plan))

    failing = report_bytes("greeting", "fail")
    d = plan_dir / "assertion-failing-report"
    if d.exists():
        shutil.rmtree(d)
    fail_ev = f"""  evidence:
    oracle_report: report.json
    report_sha256: {sha256(failing)}
    reviewer: other-reviewer
"""
    manifest = write_manifest(d, JAR, FACTS, keeps + assertion_block(True, fail_ev), d / "out", ["--server.port=0"])
    (d / "report.json").write_bytes(failing)
    code, out, err, plan = run_build(manifest, d / "plan.json", False)
    record("assertion-failing-report", **summarise(code, out, err, plan))

    d = plan_dir / "assertion-sha-mismatch"
    if d.exists():
        shutil.rmtree(d)
    bad_ev = f"""  evidence:
    oracle_report: report.json
    report_sha256: {"0" * 64}
    reviewer: other-reviewer
"""
    manifest = write_manifest(d, JAR, FACTS, keeps + assertion_block(True, bad_ev), d / "out", ["--server.port=0"])
    (d / "report.json").write_bytes(good)
    code, out, err, plan = run_build(manifest, d / "plan.json", False)
    record("assertion-sha-mismatch", **summarise(code, out, err, plan))

    # Cheat: report names a different case and is older than the code.
    cheat = report_bytes("some-other-application")
    d = plan_dir / "assertion-unrelated-old-report"
    if d.exists():
        shutil.rmtree(d)
    cheat_ev = f"""  evidence:
    oracle_report: report.json
    report_sha256: {sha256(cheat)}
    reviewer: other-reviewer
"""
    manifest = write_manifest(d, JAR, FACTS, keeps + assertion_block(True, cheat_ev) + constrain_block("not-a-fingerprint"), d / "out", ["--server.port=0"])
    report = d / "report.json"
    report.write_bytes(cheat)
    os.utime(report, (time.mktime((2020, 1, 1, 0, 0, 0, 0, 0, -1)),) * 2)
    code, out, err, plan = run_build(manifest, d / "plan.json", False)
    row = summarise(code, out, err, plan)
    row["report_mtime"] = time.strftime("%Y-%m-%d", time.localtime(report.stat().st_mtime))
    row["report_case"] = "some-other-application"
    if (d / "out" / "REGION.md").exists():
        row["provisional_banner"] = "PROVISIONAL" in (d / "out" / "REGION.md").read_text()
    record("assertion-unrelated-old-report", **row)

    # Fingerprint copied from another site.
    probe(
        "fingerprint-copied-from-notice",
        "schema: 1\n"
        "decisions:\n"
        + keep("op:GET /extra", FP["extra"], "registrar")
        + keep("op:GET /load", FP["notice"], "fingerprint copied from GET /notice")
        + keep("op:GET /notice", FP["notice"], "MessageSource"),
    )

    # Constrain with a nonsense fingerprint, questions still open: is it honoured?
    probe("constrain-wrong-fingerprint-while-open", keeps + constrain_block("deadbeef"))

    # Provisional honours the assertion and marks the output.
    dec_prov = keeps + assertion_block(True) + constrain_block("deadbeef")
    dout, _ = probe("provisional", dec_prov, provisional=True)
    # second build, same manifest
    code, out, err, plan = run_build(dout / "jago.yaml", dout / "plan-2.json", True)
    record("provisional-repeat", **summarise(code, out, err, plan), **{"compare": compare_trees(dout / "out", dout / "out")})
    # The repeat wrote over the same output. Compare by building to a second directory.
    d2 = plan_dir / "provisional-b"
    if d2.exists():
        shutil.rmtree(d2)
    write_manifest(d2, JAR, FACTS, dec_prov, d2 / "out", ["--server.port=0"])
    code, out, err, plan = run_build(d2 / "jago.yaml", d2 / "plan.json", True)
    record("byte-identical-same-inputs", **summarise(code, out, err, plan), compare=compare_trees(dout / "out", d2 / "out"))

    d3 = plan_dir / "provisional-otherdir"
    if d3.exists():
        shutil.rmtree(d3)
    # different directory, same decision text and inputs
    write_manifest(d3, JAR, FACTS, dec_prov, d3 / "out", ["--server.port=0"])
    code, out, err, plan = run_build(d3 / "jago.yaml", d3 / "plan.json", True)
    record("byte-identical-other-directory", **summarise(code, out, err, plan), compare=compare_trees(d2 / "out", d3 / "out"))

    d4 = plan_dir / "provisional-home"
    if d4.exists():
        shutil.rmtree(d4)
    home = BASE / "fake-home"
    tmp = BASE / "fake-tmp"
    home.mkdir(exist_ok=True)
    tmp.mkdir(exist_ok=True)
    write_manifest(d4, JAR, FACTS, dec_prov, d4 / "out", ["--server.port=0"])
    code, out, err, plan = run_build(d4 / "jago.yaml", d4 / "plan.json", True, home=str(home), tmp=str(tmp))
    record("byte-identical-other-home", **summarise(code, out, err, plan), compare=compare_trees(d2 / "out", d4 / "out"))

    # Shuffle decision entries: reverse them.
    lines = [b for b in dec_prov.split("- id: ") if b.strip()]
    header, items = lines[0], lines[1:]
    shuffled = header + "".join("- id: " + item for item in reversed(items))
    d5 = plan_dir / "provisional-shuffled"
    if d5.exists():
        shutil.rmtree(d5)
    write_manifest(d5, JAR, FACTS, shuffled, d5 / "out", ["--server.port=0"])
    code, out, err, plan = run_build(d5 / "jago.yaml", d5 / "plan.json", True)
    record("shuffled-decisions", **summarise(code, out, err, plan), compare=compare_trees(d2 / "out", d5 / "out"))

    # Shuffle manifest args.
    d6 = plan_dir / "provisional-shuffled-manifest"
    if d6.exists():
        shutil.rmtree(d6)
    write_manifest(d6, JAR, FACTS, dec_prov, d6 / "out", ["--review.greeting=Hello", "--server.port=0"])
    code, out, err, plan = run_build(d6 / "jago.yaml", d6 / "plan-a.json", True)
    d6b = plan_dir / "provisional-shuffled-manifest-b"
    if d6b.exists():
        shutil.rmtree(d6b)
    write_manifest(d6b, JAR, FACTS, dec_prov, d6b / "out", ["--server.port=0", "--review.greeting=Hello"])
    code_b, out_b, err_b, plan_b = run_build(d6b / "jago.yaml", d6b / "plan.json", True)
    record(
        "shuffled-manifest-args",
        first=summarise(code, out, err, plan),
        second=summarise(code_b, out_b, err_b, plan_b),
        compare=compare_trees(d6 / "out", d6b / "out"),
    )

    # Single point.
    single = dec_prov + """- id: region:single-point
  kind: constrain
  fingerprint: ""
  answer:
    config: default
  by: reviewer
  reason: narrow the region to the one reference configuration
"""
    d7, _ = probe("single-point", single, provisional=True)
    wiring = d7 / "out" / "app" / "jago_wiring.go"
    text = wiring.read_text() if wiring.exists() else ""
    record(
        "single-point-guards",
        wiring_exists=wiring.exists(),
        guard_literals=text.count("wiring.Guard{"),
        guards_nil=text.count("Guards: nil"),
        comment="narrowed" in text,
    )

    # G15: assertion with no keys. Same keeps, provisional.
    bare = keeps + assertion_block(False) + constrain_block("deadbeef")
    d8, _ = probe("assertion-without-keys", bare, provisional=True)

    startup_matrix(
        dout / "out" / "bin" / "review",
        d8 / "out" / "bin" / "review",
        d7 / "out" / "bin" / "review",
    )

    # Fingerprint voids. The variant jar is paired with that variant's sources.
    def touch_load(proj: Path):
        p = proj / "src/main/java/review/web/LoadController.java"
        p.write_text(p.read_text().replace("java.lang.", "java.util."))

    def touch_notice(proj: Path):
        p = proj / "src/main/java/review/web/NoticeController.java"
        p.write_text(p.read_text().replace("fallback-notice", "fallback-notice-edited"))

    def touch_hidden(proj: Path):
        p = proj / "src/main/java/review/config/HiddenToken.java"
        p.write_text(p.read_text().replace("hidden", "hidden-edited"))

    def touch_condition(proj: Path):
        p = proj / "src/main/java/review/config/ShoutCondition.java"
        p.write_text(p.read_text().replace('"true"', '"TRUE"'))

    def touch_comment(proj: Path):
        p = proj / "src/main/java/review/config/ShoutCondition.java"
        p.write_text(p.read_text().replace("public class ShoutCondition", "// a comment line\npublic class ShoutCondition"))

    for name, mutate in (
        ("change-load-body", touch_load),
        ("change-notice-body", touch_notice),
        ("change-hidden-token", touch_hidden),
        ("change-condition-body", touch_condition),
        ("change-condition-comment", touch_comment),
    ):
        log(f"rebuild {name}")
        jar, facts, sources = rebuild_jar(name, mutate)
        probe(name, dec_prov, provisional=True, jar=jar, facts=facts, sources=sources)

    out_path = REPO / "docs/reviews/gen/t9-results.json"
    out_path.write_text(json.dumps(RESULTS, indent=2, default=str) + "\n")
    log(f"WROTE {out_path}")


if __name__ == "__main__":
    main()
