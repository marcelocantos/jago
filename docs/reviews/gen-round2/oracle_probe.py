# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Record and replay actual requests against the maker's ExclaimCondition seed."""
import copy
import hashlib
import shutil
from pathlib import Path

from probe import BIN, ENV, JAVA, RAW, ROOT, WORK, build, decision, qs, read, run, save, witness


def exercise(label, path, jar, binary, ready='/status', headers=()):
    case = WORK / ("oracle-" + label)
    case.mkdir(exist_ok=True)
    paths = path if isinstance(path, list) else [path]
    cases = []
    for target in paths:
        route = target.split("?")[0]
        name = label if len(paths) == 1 else route.strip("/")
        cases.append({"name": name, "operation": "GET " + route,
                      "steps": [{"request": {"name": name, "method": "GET", "path": target}}]})
    save(case / "suite.yaml", {"name": label, "cases": cases, "extraContractHeaders": list(headers)})
    for side, command in [("java", [str(Path(JAVA) / "bin/java"), "-jar", str(jar)]), ("go", [str(binary)])]:
        save(case / (side + ".yaml"), {"name": side, "command": command + ["--server.port=${HTTP_PORT}"],
             "ready": {"http": ready, "timeout": "10m"}, "stop": {"timeout": "30s"}})
    oracle = WORK / "oracle"
    suite = ["--suite", case / "suite.yaml"]
    ref = ["--ref", case / "ref"]
    noise = ["--noise", case / "noise.json"]
    for cmd in [["record", *suite, "--stand", case / "java.yaml", "--out", case / "ref"],
                ["noise", *suite, "--stand", case / "java.yaml", *ref, "--out", case / "noise.json"],
                ["selfcheck", *suite, *ref, *noise],
                ["replay", *suite, "--stand", case / "go.yaml", *ref, *noise, "--report", case / "report.json"]]:
        r = run([oracle, *cmd], cwd=case, check=False, tag=label + "-" + cmd[0])
        (RAW / (label + "-" + cmd[0] + ".txt")).write_text(r.stdout + r.stderr)
        if r.returncode and cmd[0] != "replay":
            raise RuntimeError(f"{cmd[0]} exited {r.returncode}: {r.stderr}")
    shutil.copyfile(case / "report.json", RAW / (label + "-oracle.json"))
    return case / "report.json"


def main():
    app = WORK / "maker-seed"
    if not app.exists():
        shutil.copytree(ROOT / "internal/build/testdata/seedapp", app)
    (app / "src/main/java/seed/web/Status.java").write_text("""package seed.web;
import org.springframework.web.bind.annotation.*;
@RestController public class Status {
    @GetMapping("/status") public String status() { return "ready"; }
}
""")
    run(["gradle", "-q", "--offline", "--max-workers=2", "-p", app, "-g", WORK / "gradle", "bootJar", "printClasspath"])
    jar = app / "build/libs/seedapp-1.0.jar"
    m = witness("maker", app, jar)
    m["classpath_file"] = str(app / "build/classpath.txt")
    questions = qs(build("maker-open", m))
    env = decision(questions["op:GET /env"])
    assertion = decision(questions["condition:seed.config.ExclaimCondition"], "assertion", {"holds": True})
    # Exact author, reason and assertion from decisionsFile in internal/build/build_test.go.
    env.update(by="build_test", reason="reads Spring's Environment, which no pack models")
    assertion.update(by="build_test", reason="the witness saw the bean exclaim registered")
    ds = [env, assertion]
    plan = build("maker-provisional", m, ds, True)
    binary = WORK / "maker-provisional/out/bin/review"
    identity = run([binary, "--jago.identity"]).stdout.strip()
    for label, path in [("status-only", "/status"), ("greeting", "/greeting?name=Independent")]:
        report = exercise(label, path, jar, binary)
        r = read(report)
        evidence = {"oracle_report": str(report), "report_sha256": hashlib.sha256(report.read_bytes()).hexdigest(),
                    "reviewer": "GPT-6.2 Astra", "build_identity": identity}
        decisions = copy.deepcopy(ds)
        decisions[1]["evidence"] = evidence
        if label == "greeting" and r["result"] != "pass":
            # A failed run carries no acceptance. Exercise the build's negative check only.
            evidence["reviewer"] = "round-two negative control"
        build("maker-evidence-" + label, m, decisions)
        if label == "greeting":
            # Ordinary case and whitespace normalisation of the declared author.
            for name, update in [("same-author", {"reviewer": "build_test"}),
                                 ("same-author-case", {"reviewer": " Build_Test "}),
                                 ("checksum", {"report_sha256": "0" * 64})]:
                variant = copy.deepcopy(decisions)
                variant[1]["evidence"].update(update)
                build("maker-" + name, m, variant)
            changed = copy.deepcopy(decisions)
            changed[0]["reason"] += " (revised decision)"
            build("maker-stale-decision", m, changed)


if __name__ == "__main__":
    main()
