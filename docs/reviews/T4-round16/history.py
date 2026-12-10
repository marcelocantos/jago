"""Replay round 15's multiset oracle, preserving site identity when pack data changes."""
from pathlib import Path
from collections import Counter
import csv,json,sys
w,s,d=map(Path,sys.argv[1:])
source=(w/"docs/reviews/T4-round14/preservation.py").read_text().split("summary, losses =")[0]
exec(compile(source,"round14-preservation","exec"))
pairs.extend((n,s/n/"old.json",s/n/"new.json") for n in ("portal","shenyu"))
expected={r[0] for r in list(csv.reader((w/"docs/reviews/T4-round15/preservation.tsv").open(),delimiter="\t"))[1:]}
assert expected.issubset({p[0] for p in pairs})
def canonical(row):
    family,*detail=row
    if family in ("jdk_members","seam_members","type","use","primitive"):
        obj=json.loads(detail[0])
        for k in ("pack","status"):obj.pop(k,None)
        return (family,json.dumps(obj,sort_keys=True),*detail[1:])
    return row
summary=[];changes=Counter();missing=[]
for name,prior,current in pairs:
    a,b=(inventory(json.loads(p.read_bytes())) for p in (prior,current))
    lost=a-b;new=b-a
    replacements={}
    for row in new:replacements.setdefault(canonical(row),[]).append(row)
    for row,count in lost.items():
        k=canonical(row)
        for match in replacements.get(k,[]):
            if not count:break
            n=min(count,new[match]);count-=n;new[match]-=n
            if n:
                oldmeta,newmeta=(json.loads(x[1]) for x in [row,match])
                changes[name,row[0],oldmeta.get("pack","-"),oldmeta["status"],newmeta.get("pack","-"),newmeta["status"]]+=n
        if count:missing.append([name,count,*row])
    summary.append([name,a.total(),b.total(),lost.total(),sum(x[1] for x in missing if x[0]==name),(b-a).total()])
for file,head,rows in [
    ("preservation",["archive","old rows","new rows","changed or lost exact rows","missing identities","new or changed exact rows"],summary),
    ("losses",["archive","count","family","identity"],missing),
    ("historical-reclassifications",["archive","family","old pack","old status","new pack","new status","sites"],[(*k,v) for k,v in sorted(changes.items())])]:
    with (d/(file+".tsv")).open("w") as f:
        writer=csv.writer(f,delimiter="\t",lineterminator="\n");writer.writerow(head);writer.writerows(rows)
