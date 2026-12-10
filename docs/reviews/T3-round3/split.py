"""Apply the rule to family names, without reading the clerk's assignments."""
from hashlib import sha256
from pathlib import Path

import yaml

services = yaml.safe_load(Path("corpus/corpus.yaml").read_text())["services"]
def digest(name):
    return sha256(name.lower().encode("utf-8")).hexdigest()

candidates = sorted(["petclinic", "reitti", "alf.io"], key=digest)
pilot = candidates[0]
t1 = next(family for family in candidates[1:] if family != "petclinic")
position = 0
for family in sorted({s["family"] for s in services}, key=digest):
    if family == pilot:
        assignment = "pilot"
    elif family == t1:
        assignment = "T1 held out"
    elif family == "petclinic":
        assignment = "exempt"
    else:
        position += 1
        assignment = f"{position} {'held out' if position % 3 == 0 else 'published'}"
    print(digest(family)[:12], family, assignment)
