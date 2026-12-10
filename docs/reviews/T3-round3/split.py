"""Calculate the split without using the clerk's table, then compare the records."""
from hashlib import sha256
import re
import subprocess

import yaml

FREEZE = "dbe202bf"
PUBLIC_FIELDS = {"name", "family", "repo", "rev", "boot_major", "features", "build_tool", "jdk", "held_out"}

def blob(commit, path):
    return subprocess.check_output(["git", "show", f"{commit}:{path}"], text=True)

def digest(name):
    return sha256(name.lower().encode("utf-8")).hexdigest()

services = yaml.safe_load(blob(FREEZE, "corpus/corpus.yaml"))["services"]
candidates = sorted(["petclinic", "reitti", "alf.io"], key=digest)
pilot = candidates[0]
t1 = next(family for family in candidates[1:] if family != "petclinic")
position = 0
rows = {}
for family in sorted({s["family"] for s in services}, key=digest):
    if family == pilot:
        role, held = "pilot", False
    elif family == t1:
        role, held = "T1", True
    elif family == "petclinic":
        role, held = "skipped", False
    else:
        position += 1
        role, held = str(position), position % 3 == 0
    rows[family] = (digest(family)[:16], role, held)
    print(family, *rows[family])

# Compare only once the independent assignments are complete.
table = re.findall(r"^\| (\d+) \| ([\w.-]+) \| `([\da-f]{16})` \| ([^|]+) \| (yes|no) \|$",
                   blob(FREEZE, "corpus/DECISIONS.md"), re.M)
assert len(table) == len(rows)
for i, (number, family, prefix, cell, value) in enumerate(table, 1):
    digest_prefix, role, held = rows[family]
    assert int(number) == i and family == list(rows)[i-1]
    assert prefix == digest_prefix and role == cell.split(",")[0].split()[0] and held == (value == "yes")

prior = {s["name"]: s for s in yaml.safe_load(blob("15927509", "corpus/corpus.yaml"))["services"]}
assert len(prior) == len(services) == 18
for s in services:
    assert all(prior[s["name"]][k] == s[k] for k in PUBLIC_FIELDS - {"held_out"})
    assert s["held_out"] == rows[s["family"]][2]
    assert re.fullmatch(r"https://github.com/[^/]+/[^/]+", s["repo"])
    assert re.fullmatch("[0-9a-f]{40}", s["rev"]) and s["boot_major"] in (2,3,4)
    assert set(s["features"]) == {"mvc","jdbc","jpa_writes","security","messaging"}
    assert all(type(v) is bool for v in s["features"].values())
    if s["held_out"]:
        assert set(s) == PUBLIC_FIELDS
    else:
        assert s["recipe"]
files = subprocess.check_output(["git","ls-tree","--name-only",f"{FREEZE}:corpus/sealed"],text=True).splitlines()
sealed = [yaml.safe_load(blob(FREEZE,"corpus/sealed/"+p)) for p in files if p.endswith(".yaml")]
assert all(s["recipe"] for s in sealed)
assert sorted(s["name"] for s in sealed) == sorted(s["name"] for s in services if s["held_out"])
assert [s["name"] for s in sealed if "t1" in s] == [t1]
print("All clerk rows, public assignments, sealed members and frozen metadata agree.")
