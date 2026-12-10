# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Check actual HTTP header differences and submit that failing report to the normal gate."""
import hashlib

from oracle_probe import exercise
from probe import JAR, WORK, build, read, run

p = WORK / "provisional"
m = read(p / "jago.yaml")
ds = read(p / "decisions.yaml")["decisions"]
binary = p / "out/bin/review"
report = exercise("registrar-header", "/ping", JAR, binary, ready="/ping", headers=["X-Stamp"])
assert read(report)["result"] == "fail", "the registrar's response header must distinguish the runs"
for d in ds:
    if d["kind"] == "assertion":
        d["evidence"] = {"oracle_report": str(report), "report_sha256": hashlib.sha256(report.read_bytes()).hexdigest(),
                         "reviewer": "round-two negative control", "build_identity": run([binary, "--jago.identity"]).stdout.strip()}
build("real-failing-report", m, ds)
