"""Join independently recorded startup, class-file and scanner inventories to product output."""
from collections import Counter, defaultdict
import csv
import hashlib
import json
from pathlib import Path
import re
import sys
import zipfile
import yaml

w,s,d=map(Path,sys.argv[1:])
catalog=yaml.safe_load((w/"packs/catalog.yaml").read_text())
prefix=tuple(p for f in catalog["frameworks"] for p in f["prefixes"])
jdk=set((w/"packs/jdk-packages.txt").read_text().splitlines())
def read(path):
    with path.open() as f: return list(csv.reader(f,delimiter="\t"))
def write(name,header,rows):
    with (d/name).open("w") as f:
        writer=csv.writer(f,delimiter="\t",lineterminator="\n")
        writer.writerow(header)
        writer.writerows([v if v!="" else "-" for v in row] for row in rows)
def report(path): return json.loads(path.read_text())
def labels(p): return ",".join(p.get("kinds") or [p["kind"]]) if p else "absent"
def participant(r): return {p["class"]:p for p in r["participants"] or []}

# Keep round 13's complete forward comparisons. Its reverse sampler assumed
# all nested first-party classes were kept. Select the reverse sample from
# the packaged top-level application before consulting the product instead.
previous=w/"docs/reviews/T4-round13/compare.py"
source=previous.read_text().replace("keys=sorted(rev)","keys=sorted(sig for sig, site in rev.items() if modules.get(site[0])=='BOOT-INF/classes')")
args=sys.argv
sys.argv=[str(previous),str(w),str(s),str(d),"baseline","portal","shenyu"]
with (s/"service-checks.log").open("w") as log:
    from contextlib import redirect_stdout
    with redirect_stdout(log): exec(compile(source,str(previous),"exec"),{"__name__":"__main__"})
sys.argv=args
(d/"reference-checks.txt").write_text("\n".join(l for l in (s/"service-checks.log").read_text().splitlines() if l.startswith(("PetClinic ","REST explicit","jdeps ","classes ","distinct direct","distinct status","portal missing ASM","shenyu missing ASM")))+"\n")
stats=[]
for n,file in [("pet","pet.json"),("rest","rest.json"),*((n,"new.json") for n in ("mall","lite","eladmin","portal","shenyu"))]:
    r=report(s/n/file)
    for k in ("primitives","seam_types","seam_members","jdk_members"):
        count=Counter(x["status"] for x in r[k] or [])
        assert not (set(count)-{"static","open","pack"})
        stats.append((n,k,count["static"],count["pack"],count["open"]))
write("statuses.tsv",("archive","list","static","pack","open"),stats)
for n in ("portal","shenyu"):
    p=s/n
    r=report(p/"new.json"); role=participant(r)
    mods=dict(read(p/"modules.tsv"))
    kept=set(r["kept_library_classes"])|{c for c,v in mods.items() if v=="BOOT-INF/classes"}
    log=(p/"boot.log").read_text()
    assert "WITNESS_READY" in log.splitlines()
    loaded=set(re.findall(r"TRACE_CLASS\tapplication\t([\w/$]+)",log))
    entered=set()
    callbacks=[]
    for _,c,m,first,*stack in read(p/"executions.tsv"):
        entered.add(c)
        if m.startswith("<"): continue
        caller=next((v for v in stack if not v.startswith(("java.base/jdk.internal.reflect.","java.base/java.lang.reflect.","jdk.internal.reflect.","java.lang.reflect."))),"")
        if not caller.startswith(("org.springframework.","org.apache.catalina.","org.hibernate.","org.apache.ibatis.","jakarta.","org.mybatis.")): continue
        callbacks.append((c,m,caller,labels(role.get(c)),",".join(role.get(c,{}).get("via",[]))))
    write(n+"-method-entries.tsv",("archived class","method","first direct framework caller","participant kinds","via"),sorted(callbacks))
    roots={t for _,t in read(p/"scan-roots.tsv")}
    inv=defaultdict(set)
    for lib in (p/"BOOT-INF/lib").glob("*.jar"):
        with zipfile.ZipFile(lib) as z:
            for f in z.namelist():
                if f.endswith(".class") and not f.startswith("META-INF/"): inv[f[:-6]].add(lib.name)
    registry=defaultdict(set)
    for bean,decl,target,*_ in read(p/"all-definitions.tsv"):
        for dotted in (decl,target):
            cls=dotted.replace(".","/").split("$$")[0]
            if cls in inv: registry[cls].add(bean)
    # MapperFactoryBean is itself the definition class. Include its real product interface.
    for _,k,c,*detail in read(p/"observations.tsv"):
        if k=="mapper" and c.replace(".","/") in inv: registry[c.replace(".","/")].add(detail[0])
    scans=[]
    for scanner,base in sorted(set(map(tuple,read(p/"scan-roots.tsv")))):
        under={c for c in inv if c.startswith(base.replace(".","/")+"/") and not c.startswith(prefix) and c.rpartition("/")[0] not in jdk}
        reg=under & registry.keys()
        scans.append((scanner,base,len(under),len(reg),",".join(sorted(reg)),",".join(sorted(under-kept)),",".join(sorted(reg-kept))))
    write(n+"-scans.tsv",("scanner","package","nested classes","registered nested classes","registered names","absent nested names","absent registered names"),scans)
    observations=[]
    issues=report(p/"issues.json")
    asm=read(d/(n+"-attribute-differences.tsv"))[1:]
    for c in sorted(set(mods)-kept):
        observed=[k for k,st in (("class-load",loaded),("method-entry",entered),("registry",registry)) if c in st]
        observations.append((c,mods[c],",".join(observed) or "-",sum(row[1]==c for row in issues),sum(row[0]==c for row in asm)))
    write(n+"-unretained.tsv",("archived class","module","live observations","javap/jdeps differences","ASM differences"),observations)
    print(n,"classes",len(mods),"of which nested",sum(v!="BOOT-INF/classes" for v in mods.values()),"loaded",len(loaded),"entered",len(entered),"omitted loaded/entered",sorted((loaded|entered)-kept),"kept differences",[(row[0],row[1]) for row in issues if row[1] in kept], [row for row in asm if row[0] in kept])
    # Location and status per top-level reference, including all secondary kinds.
    obs={}
    for row in read(p/"observations.tsv"):
        _,k,c,*detail=row
        if k in ("factory","scheduled","condition","aspect","configuration-properties","advice","message-converter","argument-resolver","interface"):
            cls=c.replace(".","/")
            if cls in mods: obs[k,cls," ".join(detail)]=labels(role.get(cls))
    write(n+"-roles.tsv",("observation","class","detail","all kinds"),[(*key,v) for key,v in sorted(obs.items())])

repairs=[]
for n,classes in (("eladmin",["WebSocketServer","SecurityUtils","RsaProperties","QueryCustomizer","BaseEntity"]),("mall",["DynamicSecurityMetadataSource"])):
    r=report(s/n/"new.json"); roles=participant(r)
    for c,p in sorted(roles.items()):
        if c.split("/")[-1] not in classes: continue
        observed=[]
        for _,k,cls,*detail in read(s/n/"observations.tsv"):
            if cls.replace(".","/")==c and k in ("websocket","jpa-callback","interface","singleton"): observed.append(" ".join([k,*detail]))
        if n=="eladmin":
            for _,cls,method,*stack in read(s/n/"executions.tsv"):
                if cls==c: observed.append(method+" <- "+" <- ".join(stack[:5]))
        repairs.append((n,c,labels(p),",".join(p["via"])," | ".join(observed)))
write("repairs.tsv",("archive","class","all kinds","via","fresh observations"),repairs)
scanrows=[]
for p in sorted(s.glob("scan-*/report.json")):
    r=report(p); name=p.parent.name
    target={"scan-empty":"entry/Pan","scan-subonly":"pantry/deep/Pan","scan-pattern":"shelf/pantry/Pan"}.get(name,"pantry/Pan")
    refs=[m for m in r["seam_members"] or [] if m["member"].startswith("org/springframework/util/StringUtils.trimAllWhitespace(")]
    found=[(m["status"],site.get("line")) for m in refs for site in m["sites"] if site["class"]==target]
    scanrows.append((name,target,target in r["kept_library_classes"],labels(participant(r).get(target)),str(found),",".join(x["primitive"] for x in r["primitives"] if x["category"]=="component-scan" and x["status"]=="open")))
write("scans.tsv",("case","Spring factory returning PineApple","kept","participant","formatter status/line","open scan"),scanrows)
r=report(s/"history/historical/reports/new/r1.json")
primitive=next(x for x in r["primitives"] if x["class"].endswith("/ReflectiveLoads") and x["member"].startswith("concatenated") and "Class.forName" in x["primitive"])
cond=next(x for x in r["participants"] if x["class"].endswith("/PlainCondition"))
method=next(x for x in r["seam_members"] if "StringUtils.hasText(Ljava/lang/String;)" in x["member"])
assert primitive["status"]=="open" and cond["kind"]=="definition-phase" and method["status"]=="open"
evidence=[json.dumps(x,sort_keys=True) for x in (primitive,cond,method)]
for f in [s/"pet/pet.json",s/"rest/pet2.json",*sorted((s/"history/round11/reports/det").glob("*.json"))]:
    evidence.append(str(f.relative_to(s))+" "+hashlib.sha256(f.read_bytes()).hexdigest())
evidence.append((s/"history/round11/static-audit.txt").read_text().splitlines()[0])
evidence.extend(l for l in (s/"history/historical.log").read_text().splitlines() if l.startswith(("DET ","EXTRA order ")))
(d/"seeds-and-repeats.txt").write_text("\n".join(evidence)+"\n")
