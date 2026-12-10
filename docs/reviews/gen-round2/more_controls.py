# Copyright 2026 Marcelo Cantos
# SPDX-License-Identifier: Apache-2.0
"""Test changes to a key reader, manifest settings, and the pack byte digest."""
import hashlib
import json
from pathlib import Path

from live import java, serve
from probe import BASE_MANIFEST, BIN, JAVA_DIR, RAW, ROOT, WORK, build, read, run, save, variant

p = WORK / "provisional"
ds = read(p / "decisions.yaml")["decisions"]
m = variant("key-reader", edits=[(JAVA_DIR + "service/PingService.java", "this.greeting = greeting;",
                                   'this.greeting = greeting + " revised";')])
build("key-reader", m, ds, True)
serve("key-reader-java", java(m["jar"]))
build("module-name", dict(BASE_MANIFEST, go_module="example.com/renamed"), ds, True)
for name in ("provisional", "module-name"):
    binary = WORK / name / "out/bin/review"
    save(RAW / (name + "-identity.json"), {"reported": run([binary, "--jago.identity"]).stdout.strip(),
         "binary_sha256": hashlib.sha256(binary.read_bytes()).hexdigest(),
         "module": (WORK / name / "out/go.mod").read_text().splitlines()[0]})

# Same frozen Go code with one pack comment added in a compiler overlay.
# Compare the already accepted genuine oracle report against that new binary.
pack = ROOT / "packs/participants.yaml"
copy = WORK / "changed-participants.yaml"
copy.write_text(pack.read_text() + "\n# Round-two identity control.\n")
overlay = WORK / "pack-overlay.json"
save(overlay, {"Replace": {str(pack): str(copy)}})
changed = WORK / "jago-changed-pack"
run(["go", "build", "-overlay", overlay, "-o", changed, "./cmd/jago"], cwd=ROOT)
d = WORK / "maker-real-acceptance"
p = run([changed, "build", "-plan", WORK / "pack-plan.json", "-o", WORK / "pack-out", d / "jago.yaml"],
        check=False, tag="stale-pack")
plan = read(WORK / "pack-plan.json")
save(RAW / "pack-change.json", {"exit": p.returncode, "identity": plan.get("build_identity"),
     "questions": plan.get("questions"), "stderr": p.stderr})
