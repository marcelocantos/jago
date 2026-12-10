from collections import Counter
from pathlib import Path
import csv, hashlib, json, re, sys, zipfile
from archives import JARS

w,s,c,d=map(Path,sys.argv[1:])
def read(p):return json.loads(p.read_bytes())
def table(name,head,rows):
    with (d/(name+".tsv")).open("w") as f:
        writer=csv.writer(f,delimiter="\t",lineterminator="\n")
        writer.writerow(head);writer.writerows(rows)
def kinds(p):return p.get("kinds") or [p["kind"]]
def reports(n):
    return read(s/n/({"rest":"rest.json","pet":"pet.json"}.get(n,"new.json")))
def sha(f):return hashlib.file_digest(f.open("rb"),"sha256").hexdigest()
def roles(r):
    return {p["class"]:p for p in r["participants"] or [] if p["kind"]!="registered"}
def open_calls(r,cls):
    return [(m["member"],v.get("member"),v.get("line"),m["status"]) for m in r["seam_members"] or [] for v in m["sites"] if v["class"]==cls and "trimAllWhitespace" in m["member"]]
stats=[];noise=[];summary=[];life=[];unseen=[];decl=[];anc=[]
for n in ["pet",*JARS]:
    r=reports(n); part=roles(r)
    for k in ["primitives","seam_types","seam_members","jdk_members"]:
        counts=Counter(x["status"] for x in r[k] or [])
        assert counts.keys()<={"open","pack","static"}
        stats.append([n,k,counts["static"],counts["pack"],counts["open"]])
    if n=="pet":continue
    unc=[h for h in part.values() if "unclassified" in kinds(h)]
    summary.append([n,len(part),len(unc),sum(h["kind"]=="unclassified" for h in unc)])
    for h in unc:noise.append([n,h["class"],",".join(kinds(h)),",".join(h.get("via",[]))])
    if n in ("eladmin","lite"):
        with (w/"docs/reviews/T4-round15/losses.tsv").open() as f:
            for row in csv.reader(f,delimiter="\t"):
                if row[0]==n:anc.append([n,row[3],row[4],row[4] in part[row[3]]["via"]])
    if n not in ("rest","shenyu"):continue
    with zipfile.ZipFile(c/JARS[n]) as z:app={x[len("BOOT-INF/classes/"):-6] for x in z.namelist() if x.startswith("BOOT-INF/classes/") and x.endswith(".class")}
    kept=app|set(r["kept_library_classes"])
    lines=re.sub(r"\x1b\[[0-9;]*m","",(s/("life-"+n)/"boot.log").read_text()).splitlines()
    assert "LIFE_READY" in lines and "LIFE_CLOSED" in lines
    called=set();other=set()
    for line in lines:
        fields=line.split("\t")
        if fields[0] not in ("LIFE","ADAPTER","INSTALLED","DEFINITION"):continue
        host=fields[1 if fields[0] in ("LIFE","INSTALLED") else 2].split("$$")[0].replace(".","/")
        if host not in kept:continue
        h=part.get(host)
        flags=",".join(kinds(h)) if h else "absent"
        if fields[0]=="LIFE":
            if fields[3] in ("onApplicationEvent","run"):
                other.add(host)
                continue
            called.add(host)
            life.append([n,host,fields[2],fields[3],fields[4],flags])
        elif fields[0]=="INSTALLED" or (fields[0]=="ADAPTER" and fields[3:]!=["false","false","null"]) or (fields[0]=="DEFINITION" and (fields[3]!="null" or fields[4] not in ("null","[(inferred)]"))):
            decl.append([n,host,fields[0],"; ".join(fields[2:] if fields[0]=="INSTALLED" else [fields[1],*fields[3:]]),flags])
    for h in part.values():
        if "lifecycle" in kinds(h) and h["class"] not in called:
            unseen.append([n,h["class"],",".join(kinds(h)),",".join(h.get("via",[])),h["class"] in other])
table("statuses",["service","list","static","pack","open"],stats)
table("unclassified",["service","host","all kinds","all reported via"],noise)
table("unclassified-counts",["service","participant hosts","includes unclassified","primary unclassified"],summary)
table("ancestry",["service","host","round-15 lost via","present at ae036377"],anc)
table("life-called",["service","host","declaring class or interface","method","container caller","CLI kinds"],sorted(set(tuple(x) for x in life)))
table("life-installed",["service","host","container evidence","method or definition","CLI kinds"],sorted(decl))
table("life-unconfirmed",["service","host","CLI kinds","via","observed other lifecycle dispatch"],sorted(unseen))
rows=[]
for p in sorted(s.glob("scan-*/report.json")):
    r=read(p); source=next(p.parent.rglob("Pan.java"))
    pkg=source.read_text().splitlines()[0][8:-1].replace(".","/")
    host=pkg+"/Pan"
    rows.append([p.parent.name,host,"PineApple",host in r["kept_library_classes"],",".join(kinds(roles(r)[host])) if host in roles(r) else "-",str(open_calls(r,host)),",".join(x["primitive"] for x in r["primitives"] or [] if x["category"]=="component-scan" and x["status"]=="open") or "-"])
table("scans",["case","factory","verified Spring result","kept","kinds","formatter call","open scan primitive"],rows)
rows=[]
for n in ("awake","second"):
    f=read(s/"routes"/(n+".json"));r=read(s/"routes"/("one.json" if n=="awake" else "two.json"))
    static=read(s/"routes/static.json")
    for b in ("scanHit","registered","hidden.Selected","posted","product","made","guarded"):
        v=f["beans"].get(b)
        if not v:continue
        for key in ("type","definition_class"):
            t=v.get(key,"").replace(".","/")
            if not t or not t.startswith(("hidden/","remote/")):continue
            rows.append([n,b,key,t,v["factory_bean"],v["factory_method"],t in static["kept_library_classes"],t in r["kept_library_classes"],str([h["beans"] for h in r["witnessed_only"] if h["class"]==t]),str(open_calls(r,t))])
table("routes",["config","bean","facts field","class","factory bean","method","static kept","reconciled kept","witnessed only","open site"],rows)
rows=[]
for n,p in [("rest",c/JARS["rest"]),("reitti",c/"reitti/src/target/reitti-app.jar"),("reitti-pilot",c/"reitti/src/target/reitti-app.jar")]:
    prior=n.endswith("pilot")
    f=read(w/"pilots/reitti/facts/default.json" if prior else s/(n+"-facts.json"))
    r=read(s/("reitti-pilot.json" if prior else n+"-reconciled.json"))
    rows.append([n,f["config"],sha(p),f["jar_sha256"],len(f["beans"]),len(r.get("witnessed_only") or []),len(r["kept_library_classes"])])
table("witness-boots",["service","config","actual jar sha256","facts sha256 of jar","beans","witnessed only","kept dependency classes"],rows)
