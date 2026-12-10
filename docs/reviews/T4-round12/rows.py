"""Compare historical site multisets. Preserve bytecode offsets, variants, multiplicity and status."""
from collections import Counter
from pathlib import Path
import json
import sys

def rows(rep):
    out = []
    def where(site):
        return tuple(site.get(k, "") for k in ("class", "member", "line", "pc", "variant"))
    for p in rep["primitives"] or []:
        out.append(("primitive", *where(p), p["primitive"], p.get("value",""), p["status"]))
    for category in ("seam_members", "jdk_members"):
        for m in rep[category] or []:
            for s in m["sites"]:
                out.append((category, m["member"], *where(s), m["status"]))
    for t in rep["seam_types"] or []:
        for cls in t["referenced_by"]:
            out.append(("type", t["type"], cls, t["status"]))
        for use in t["uses"]:
            out.append(("use", t["type"], use, t["status"]))
    for p in rep["participants"] or []:
        out.append(("participant", json.dumps(p, sort_keys=True), ""))
    for c in rep["kept_library_classes"]:
        out.append(("kept", c, ""))
    return Counter(out)

def compare(label, old, new):
    a,b = (rows(json.loads(p.read_text())) for p in (old,new))
    print(label, sum(a.values()), sum(b.values()), (a-b).total(), (b-a).total(), sep="\t")
    for row,count in (a-b).items():
        alternatives = [r[-1] for r in b if r[:-1] == row[:-1]]
        print(label, count, *row, alternatives, sep="\t", file=sys.stderr)

hist, ten, eleven = map(Path, sys.argv[1:])
print("fixture\tprevious rows\treview rows\tprevious only\treview only")
for parent, new, prefix in ((hist / "parent", hist / "new", "r1-9"), (ten / "old", ten / "new", "r10")):
    for p in sorted(parent.glob("*.json")):
        if not p.name.startswith("det-"):
            compare(prefix + "/" + p.stem, p, new / p.name)
for p in sorted(eleven.glob("parent-*.json")):
    compare("r11/" + p.stem.removeprefix("parent-"), p, eleven / p.name.removeprefix("parent-"))
