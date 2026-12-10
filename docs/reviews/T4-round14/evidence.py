"""Publish compact class/role inventories and JVM witnesses without application configuration values."""
from collections import Counter, defaultdict
from pathlib import Path
import csv
import json
import sys
import yaml

w,s,d=map(Path,sys.argv[1:])
catalog=yaml.safe_load((w/"packs/catalog.yaml").read_text())
direct_annotations={a for members in catalog["annotation_participants"].values() for a in members}
def rows(p):
    with p.open() as f: return list(csv.reader(f,delimiter="\t"))
def save(name,head,data):
    with (d/name).open("w") as f:
        print(*head,sep="\t",file=f)
        for r in data: print(*("-" if v=="" else v for v in r),sep="\t",file=f)
def roles(rep):
    found=defaultdict(set)
    for p in rep["participants"] or ():
        found[p["class"]].update(p.get("kinds") or [p["kind"]])
    return found

p=s/"eladmin"
rep=json.loads((p/"new.json").read_text())
role=roles(rep)
anns=defaultdict(set)
for c,loc,k,a in rows(p/"attrs.tsv"):
    if k=="annotation" and a not in direct_annotations and (loc=="" or "(" in loc):
        anns[a,c].add(loc or "<class>")
save("eladmin-annotations-outside-catalogue.tsv",("annotation","archived class","reported kinds","class or containing method (including its parameter/type-use annotations)"),
     [(a,c,",".join(sorted(role[c])) or "absent",", ".join(sorted(v))) for (a,c),v in sorted(anns.items())])
mods=dict(rows(p/"modules.tsv"))
kept=set(rep["kept_library_classes"])
scan=[]
for scanner,base in sorted(set(map(tuple,rows(p/"scan-roots.tsv")))):
    classes=[c for c in mods if c.startswith(base.replace(".","/")+"/")]
    missed=[c for c in classes if mods[c]!="BOOT-INF/classes" and c not in kept]
    scan.append((scanner,base,len(classes),len(missed),",".join(missed)))
save("eladmin-scan-roots.tsv",("scanner","package","first-party archived classes","absent","names"),scan)
save("eladmin-method-entries.tsv",("class","method","first execution and callers"),
     [(r[1],r[2]," <- ".join(r[3:10])) for r in rows(p/"executions.tsv")])
checks=[]
for name in ("marker","placeholder","default","property","composite","delimited","empty","subonly","split"):
    report=json.loads((s/("scan-"+name)/"report.json").read_text())
    target={"empty":"entry/Pan","subonly":"pantry/deep/Pan"}.get(name,"pantry/Pan")
    fmt=next((site for m in report["seam_members"] or [] if m["member"].startswith("org/springframework/util/StringUtils.trimAllWhitespace(") and m["status"]=="open" for site in m["sites"] if site["class"]==target),{})
    checks.append((name,target,target in report["kept_library_classes"],",".join(sorted(roles(report)[target])),fmt.get("line",""),"; ".join(p["primitive"] for p in report["primitives"] if p["category"]=="component-scan" and p["status"]=="open")))
save("scans.tsv",("archive","factory","kept","participant kinds","open formatter line","open scan"),checks)
p=s/"lite"
role=roles(json.loads((p/"new.json").read_text()))
live=[]
for obs,k,c,*rest in rows(p/"observations.tsv"):
    if k not in ("scheduled","initialized-self","advised-by","configuration-properties"): continue
    if c.rsplit(".",1)[-1] not in {"CouponJob","DbJob","OrderJob","TaskService","SystemInistService","NotifyService","ExpressProperties","NotifyProperties","StorageProperties"}: continue
    live.append((c,k," ".join(rest),",".join(sorted(role[c.replace(".","/")]))))
save("lite-repairs.tsv",("class","live observation","detail","reported kinds"),sorted(live))

counts=[]
for service,file in (("pet","pet.json"),("rest","rest.json"),("mall","new.json"),("lite","new.json"),("eladmin","new.json")):
    report=json.loads((s/service/file).read_text())
    for key in ("primitives","seam_types","seam_members","jdk_members"):
        ct=Counter(r["status"] for r in report[key] or [])
        counts.append((service,key,ct["static"],ct["pack"],ct["open"],ct.total()-ct["static"]-ct["pack"]-ct["open"]))
save("status-counts.tsv",("archive","list","static","pack","open","other"),counts)

for name in ("reference-checks.txt", "eladmin-checks.txt"):
    path=d/name
    path.write_text(path.read_text().rstrip()+"\n")
