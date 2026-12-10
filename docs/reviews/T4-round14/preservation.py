"""Compare previous/current multisets. Match a previous primary kind against every current kind."""
import json
import sys
from collections import Counter
from pathlib import Path

w, s, out = map(Path, sys.argv[1:])
sys.path.insert(0, str(w/"docs/reviews/T4-round13"))
from compare import counter

def inventory(rep):
    rows = counter(rep)
    for p in rep.get("participants") or []:
        for key in ("via", "names"):
            rows.update((key,p["class"],x) for x in p.get(key) or [])
        for kind in set([p["kind"], *p.get("kinds", [])]):
            rows["role", p["class"], kind] += 1
    for key in ("missing_classes", "unparsed_class_files"):
        rows.update((key, c) for c in rep.get(key) or [])
    return rows

pairs = [(n, s/n/"old.json", s/n/f) for n,f in [
    ("pet","pet.json"), ("rest","rest.json"), ("mall","new.json"), ("lite","new.json"), ("eladmin","new.json")]]
for prefix, old, new in [
    ("r1-9", s/"history/historical/reports/parent", s/"history/historical/reports/new"),
    ("r10", s/"ten/old", s/"ten/new")]:
    pairs.extend((f"{prefix}/{p.stem}", p, new/p.name) for p in sorted(old.glob("*.json")) if not p.name.startswith("det-"))
for prefix, folder, stem in [("r11", s/"history/round11/reports", "parent-"), ("r12", s/"fixtures", "old-")]:
    pairs.extend((f"{prefix}/{p.stem[len(stem):]}", p, p.with_name(p.name[len(stem):])) for p in sorted(folder.glob(stem+"*.json")))
pairs.extend((p.parent.name,p.parent/"old.json",p) for p in sorted(s.glob("scan-*/report.json")) if (p.parent/"old.json").exists())
pairs.extend((n,s/n/"old.json",s/n/"report.json") for n in ("pos","hierarchy","modular"))
summary, losses = [], []
for name, old, new in pairs:
    a,b = [inventory(json.loads(p.read_text())) for p in (old,new)]
    diff = a-b
    summary.append((name,a.total(),b.total(),diff.total(),(b-a).total()))
    losses.extend((name,count,*row) for row,count in sorted(diff.items()))
for name, head, rows in [
    ("preservation","archive\told\tnew\tlost\tadded",summary),
    ("losses","archive\tcount\tfamily\tidentity",losses)]:
    (out/(name+".tsv")).write_text(head+"\n"+"".join("\t".join(map(str,r))+"\n" for r in rows))
