# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Positive control and stale-evidence negative controls using independently recorded requests."""
import copy
import hashlib
from pathlib import Path

from oracle_probe import exercise
from probe import BIN, RAW, WORK, build, read, run, save

d = WORK / "maker-provisional"
m = read(d / "jago.yaml")
ds = read(d / "decisions.yaml")["decisions"]
binary = d / "out/bin/review"
identity = run([binary, "--jago.identity"]).stdout.strip()
report = exercise("both-routes", ["/greeting?name=Independent", "/status"], m["jar"], binary)
data = read(report)
if data["result"] == "pass":
    ds[1]["evidence"] = {"oracle_report": str(report), "report_sha256": hashlib.sha256(report.read_bytes()).hexdigest(),
                         "reviewer": "GPT-6.2 Astra", "build_identity": identity}
    build("maker-real-acceptance", m, ds)
    changed = copy.deepcopy(ds)
    changed[0]["reason"] += " (revised)"
    build("maker-stale-accepted-report", m, changed)
    final = WORK / "maker-real-acceptance/out/bin/review"
    if final.exists():
        case = WORK / "oracle-both-routes"
        stand = read(case / "go.yaml")
        stand["command"][0] = str(final)
        save(case / "accepted.yaml", stand)
        p = run([WORK / "oracle", "replay", "--suite", case / "suite.yaml", "--stand", case / "accepted.yaml",
                 "--ref", case / "ref", "--noise", case / "noise.json", "--report", RAW / "accepted-replay.json"],
                cwd=case, tag="accepted-replay", check=False)
        (RAW / "accepted-replay.txt").write_text(p.stdout + p.stderr)
