# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
from collections import Counter
import hashlib
import os
from pathlib import Path

import yaml

from probe import BIN, ENV, RAW, ROOT, WORK, read, run, save

env = dict(ENV, JAGO_INPUTS=os.environ["JAGO_INPUTS"])
exp = ROOT / "pilots/petclinic-rest/experiment-jpa-tm"
m = yaml.safe_load((exp / "jago.yaml").read_text())
m["facts"] = str(ROOT / "pilots/petclinic-rest/facts")
m["output"] = "out"
ds = yaml.safe_load((exp / "decisions.yaml").read_text())
report = ROOT / "pilots/petclinic-rest/reports/reference-proxy-only.json"
proxy_identity = run([WORK / "pet/bin/petclinic", "--jago.identity"]).stdout.strip()
for name, update in [("unrelated-unbound", {}), ("different-build", {"build_identity": proxy_identity})]:
    p = WORK / ("replacement-" + name)
    p.mkdir(exist_ok=True)
    for d in ds["decisions"]:
        if d["kind"] == "replacement":
            d["evidence"] = {"oracle_report": str(report), "report_sha256": hashlib.sha256(report.read_bytes()).hexdigest(),
                             "reviewer": "negative control", **update}
    save(p / "jago.yaml", m)
    save(p / "decisions.yaml", ds)
    run([BIN, "build", "-plan", p / "plan.json", p / "jago.yaml"], cwd=p, env=env, check=False, tag=p.name)
    plan = read(p / "plan.json")
    save(RAW / (p.name + ".json"), [q for q in plan["questions"] if q["id"].startswith("bean:")])

# Recount the original reference facts, with no application-side tally as input.
out = {}
for service, trace, path in [("reitti", "reitti", "pilots/reitti/facts/default.json"),
                             ("petclinic", "pet", "pilots/petclinic-rest/facts/reference.json")]:
    f = set(read(ROOT / path)["beans"])
    t = set(read(RAW / (trace + "-trace.json")))
    out[service] = dict(spring=len(f), both=len(f & t), jago_only=sorted(t-f), spring_only=sorted(f-t))
save(RAW / "recount.json", out)
counts = {}
for name, folder, plan_path in [("petclinic", ROOT / "pilots/petclinic-rest", WORK / "pet-plan.json"),
                                 ("experiment", exp, WORK / "exp-plan.json"),
                                 ("reitti", ROOT / "pilots/reitti", WORK / "reitti-plan.json"),
                                 ("review", WORK / "provisional", WORK / "provisional/plan.json")]:
    decisions = folder / "decisions.yaml"
    ds = yaml.safe_load(decisions.read_text())["decisions"] if decisions.exists() else []
    plan = read(plan_path)
    counts[name] = {"input_count": dict(Counter(d["kind"] for d in ds)), "reported": plan["decisions"],
                    "lanes": dict(Counter(op["lane"] for op in plan["operations"])),
                    "questions": len(plan["questions"] or [])}
save(RAW / "decision-counts.json", counts)
