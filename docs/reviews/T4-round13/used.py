"""Classify directly observed call/field/type instructions and check the caller in the product."""
import json
import sys
from collections import Counter
from pathlib import Path
import yaml

w,s,d=map(Path,sys.argv[1:])
p=s/"mall"
families=tuple(x for f in yaml.safe_load((w/"packs/catalog.yaml").read_text())["frameworks"] for x in f["prefixes"])
jdk=set((w/"packs/jdk-packages.txt").read_text().splitlines())
models={}
for path in sorted((w/"packs/models").glob("*.yaml")):
    models.update(yaml.safe_load(path.read_text()).get("types") or {})
rep=json.loads((p/"new.json").read_text())
types={(c,m["type"]) for m in rep["seam_types"] for c in m["referenced_by"]}
sites={(t["class"],t.get("member",""),m["member"]) for k in ("seam_members","jdk_members") for m in rep[k] for t in m["sites"]}
out=[]
for row in sorted(set((p/"executed-calls.tsv").read_text().splitlines())):
    c,decl,line,op,target=row.split("\t")
    owner,_,member=target.partition(".")
    if owner.startswith("["): continue
    family="jdk" if owner.rpartition("/")[0] in jdk else "seam" if owner.startswith(families) else None
    if not family: continue
    if family=="jdk" and op=="type":continue
    rule=models.get(owner) or {}
    if op=="type":
        covered=owner in models
        found=(c,target) in types
    else:
        entries=rule.get("members") or {}
        covered=bool(rule.get("all_members")) or any(member==k or member.startswith(k+"(") for k in entries)
        found=(c,decl,target) in sites
    out.append((c,decl,line,op,target,family,("pack" if covered else "open"),"present" if found else "absent"))
(d/"mall-executed-sites.tsv").write_text("class\tmethod\tline\topcode family\ttarget\tlist\tmodel coverage\tcaller site\n"+"".join("\t".join(row)+"\n" for row in out))
print(Counter((r[5],r[6],r[7]) for r in out))
