# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Remaining round-one controls, using real replay output where evidence is supplied."""
import copy
import hashlib

from probe import BASE_MANIFEST, BIN, LOAD, NOTICE, RAW, ROOT, WORK, build, digest_tree, read, run, save

ds = read(WORK / "provisional/decisions.yaml")["decisions"]
report = ROOT / "pilots/petclinic-rest/reports/reference-proxy-only.json"
ev = dict(oracle_report=str(report), report_sha256=hashlib.sha256(report.read_bytes()).hexdigest(),
          reviewer="negative control")
for target, kind in [(LOAD, "lower-lane"), (NOTICE, "replacement"), (NOTICE, "assertion")]:
    changed = copy.deepcopy(ds)
    for d in changed:
        if d["id"] == target:
            d["kind"] = kind
            if kind != "lower-lane":
                d["evidence"] = ev
    build("old-" + kind, BASE_MANIFEST, changed)
changed = copy.deepcopy(ds)
for d in changed:
    if d["kind"] == "assertion":
        d["evidence"] = ev
build("old-unrelated", BASE_MANIFEST, changed)
for name, args in [("args-forward", ["--review.greeting=Hello", "--server.port=0"]),
                   ("args-reverse", ["--server.port=0", "--review.greeting=Hello"])]:
    m = copy.deepcopy(BASE_MANIFEST)
    m["reference_configs"][0]["args"] = args
    build(name, m, ds, True)
    save(RAW / (name + "-hashes.json"), digest_tree(WORK / name / "out"))
out = WORK / "provisional/out"
before = digest_tree(out)
p = run([BIN, "build", "-provisional", "-plan", WORK / "repeat-plan.json", WORK / "provisional/jago.yaml"],
        tag="in-place-repeat")
after = digest_tree(out)
save(RAW / "in-place-repeat.json", {"stdout": p.stdout, "files": len(after), "equal": before == after,
     "same_plan": (WORK / "repeat-plan.json").read_bytes() == (WORK / "provisional/plan.json").read_bytes()})
