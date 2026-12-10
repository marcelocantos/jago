"""Preserve old site identity, participant kinds and each former explanation."""
from collections import Counter,defaultdict
from pathlib import Path
import sys,json
from compare import counter,report

w,s,d=map(Path,sys.argv[1:])
pairs=[(n,s/n/"old.json",s/n/out) for n,out in (("pet","pet.json"),("rest","rest.json"),("mall","new.json"),("lite","new.json"))]
for p in (s/"fixtures").glob("old-*.json"):
    pairs.append(("r12/"+p.stem[4:],p,p.with_name(p.name[4:])))
changes=[]
counts=[]
for n,o,f in sorted(pairs):
    old,new=report(o),report(f)
    a,b=counter(old),counter(new)
    counts.append((n,sum(a.values()),sum(b.values()),sum((a-b).values()),sum((b-a).values())))
    if a-b: raise ValueError((n,list((a-b).items())[:8]))
    get=lambda r:{p["class"]:p for p in r["participants"] or [] if p["kind"]!="registered"}
    before,after=get(old),get(new)
    for cls,p in sorted(before.items()):
        q=after[cls]
        lost=set(p.get("via",[]))-set(q.get("via",[]))
        if lost or p["kind"]!=q["kind"]:
            changes.append((n,cls,p["kind"],q["kind"],",".join(sorted(lost)) or "-"))
(d/"service-regressions.tsv").write_text("archive\told rows\tnew rows\told only\tnew only\n"+"".join("\t".join(map(str,row))+"\n" for row in counts))
(d/"participant-changes.tsv").write_text("archive\tclass\told kind\tnew kind\tformer via no longer shown\n"+"".join("\t".join(row)+"\n" for row in changes))
