"""Publish each independent operand, a real framework consumer and its isolated sweep result."""
from collections import Counter, defaultdict
import csv
import json
from pathlib import Path
import sys
import subprocess
import yaml

w,s,d=map(Path,sys.argv[1:])
catalog=yaml.safe_load((w/"packs/catalog.yaml").read_text())
ann={a for group in catalog["annotation_participants"].values() for a in group}
ext={a for group in catalog["extension_points"].values() for a in group}
scans=set(catalog["scan_annotations"])

def read(path):
    with path.open() as f: return list(csv.reader(f,delimiter="\t"))
def write(file,cols,rows):
    with (d/file).open("w") as f:
        t=csv.writer(f,delimiter="\t",lineterminator="\n")
        t.writerow(cols); t.writerows(rows)
java=Path(subprocess.check_output(["/usr/libexec/java_home","-v","21"],text=True).strip())
image=subprocess.check_output([java/"bin/jimage","list",java/"lib/modules"],text=True)
platform={line.strip()[:-6] for line in image.splitlines() if line.strip().endswith(".class")}
results=[]; sampleuses=[]; summary=[]
for svc in ("portal","shenyu","eladmin"):
    p=s/svc
    refs=defaultdict(list)
    for family,target,*consumer in read(p/"consumers.tsv"):
        refs[family,target].append(consumer)
    r=json.loads((p/"probe-report.json").read_text())
    types={x["type"]:x for x in r["seam_types"]}
    participants={x["class"]:x for x in r["participants"]}
    probes={a:(name,pos) for a,name,pos in read(p/"probes.tsv")}
    counts=Counter()
    for api,(cls,site) in probes.items():
        seam=types.get(api,{})
        status=seam["status"] if cls in (seam.get("referenced_by") or []) else "absent"
        row=participants.get(cls,{})
        kinds=",".join(row.get("kinds") or ([row["kind"]] if row else [])) or "absent"
        via=",".join(row.get("via",[]))
        if status=="absent" and api in platform: status="JDK (jimage)"
        counts[status]+=1
        for (family,t),consumers in refs.items():
            if t!=api: continue
            listing="extension_points" if site=="supertype" else ("scan_annotations" if family=="package-selector" else "annotation_participants")
            direct=api in {"extension_points":ext,"scan_annotations":scans,"annotation_participants":ann}[listing]
            example=min(consumers)
            results.append((svc,api,family,listing,"yes" if direct else "no",cls,site,status,kinds,via,*example,len(consumers)))
    summary.append((svc,len(probes),counts["open"],counts["pack"],counts["JDK (jimage)"],counts["absent"],sum(cls in participants for cls,_ in probes.values())))
    if not (p/"attrs.tsv").exists(): continue
    product=json.loads((p/"new.json").read_text())
    real={x["class"]:x for x in product["participants"]}
    live={row[2].replace(".","/") for row in read(p/"observations.tsv") if row[1] in ("singleton","factory","advice","scheduled")}
    for c,method,kind,t in sorted(set(tuple(row) for row in read(p/"attrs.tsv"))):
        if t not in probes or kind!="annotation" or t in ann: continue
        role=real.get(c,{})
        sampleuses.append((svc,t,c,method or "<class>",c in live,",".join(role.get("kinds") or ([role["kind"]] if role else [])) or "absent"))
write("catalogue.tsv",("classpath","API","discovery","catalogue list","direct entry","isolated class","position","seam status","participant kinds","via","consumer jar","consumer class/resource","method","line","operation","consumer sites"),sorted(results))
write("catalogue-real-annotations.tsv",("service","annotation outside direct participant list","archived class","declaration","live bean/factory","actual participant kinds"),sampleuses)
write("catalogue-counts.tsv",("classpath","distinct isolated probes","open seam","pack seam","JDK platform","unexplained absent seam","probe hosts with a participant row"),summary)
