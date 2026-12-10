"""Correlate independent per-declaration inventories and observed Spring objects with sweep JSON."""
from collections import Counter, defaultdict
from pathlib import Path
import csv
import json
import re
import sys
import yaml

w,s,d=map(Path,sys.argv[1:4])
catalog=yaml.safe_load((w/"packs/catalog.yaml").read_text())
prefix=tuple(p for fw in catalog["frameworks"] for p in fw["prefixes"])
jdk=set((w/"packs/jdk-packages.txt").read_text().splitlines())
def seam(t):
    return t.startswith(prefix) and t.rpartition("/")[0] not in jdk

def report(file):
    return json.loads(file.read_text())

def counter(rep):
    rows=Counter()
    for k in ("jdk_members","seam_members"):
        for m in rep[k] or []:
            for site in m["sites"]:
                rows[k,json.dumps({key:v for key,v in m.items() if key!="sites"},sort_keys=True),json.dumps(site,sort_keys=True)]+=1
    for t in rep["seam_types"] or []:
        meta=json.dumps({key:v for key,v in t.items() if key not in ("referenced_by","uses")},sort_keys=True)
        for c in t["referenced_by"]: rows["type",meta,c]+=1
        for u in t["uses"]: rows["use",meta,u]+=1
    for p in rep["primitives"] or []: rows["primitive",json.dumps(p,sort_keys=True)]+=1
    for c in rep["kept_library_classes"]: rows["kept",c]+=1
    for p in rep["participants"] or []:
        identity=json.dumps(p,sort_keys=True) if p["kind"]=="registered" else p["class"]
        rows["participant",identity]+=1
    return rows

def regress(work,new,old):
    a,b=counter(old),counter(new)
    print(work.name,"rows old/current, lost, added",sum(a.values()),sum(b.values()),sum((a-b).values()),sum((b-a).values()))
    for row,n in (a-b).items(): print("LOSS",n,*row)

def baseline():
    p=s/"pet"
    lines=[l.split() for l in (p/"jdeps.txt").read_text().splitlines() if l.startswith(" ")]
    deps={l[2] for l in lines if len(l)>3 and l[-1]!="classes"}
    fw,jd=(set((w/f"docs/reviews/T4/petclinic-jdeps-{k}.txt").read_text().splitlines()) for k in ("framework","jdk"))
    got={t["type"].replace("/",".") for t in report(p/"pet.json")["seam_types"]}
    print("PetClinic",len(deps),len(fw),len(jd),"missing frozen edges",sorted((fw|jd)-deps),"extra",sorted(deps-fw-jd),"missing seam",sorted(fw-got),"extra seam",sorted(got-fw),"JDK in seam",sorted(jd&got))
    p=s/"rest"; rep=report(p/"rest.json")
    regress(p,rep,report(p/"old.json"))
    observed=Counter()
    for m in rep["seam_members"]:
        for site in m["sites"]:
            if not site.get("line") and not site.get("pc"):
                observed[site["class"].replace("/","."),site.get("member",""),m["member"]]+=1
    rows=list(csv.reader((p/"metadata.tsv").read_text().splitlines(),delimiter="\t"))[1:]
    need=Counter()
    for c,decl,line,kind,member,model,_ in rows:
        decl=decl.partition(" parameter ")[0]
        if decl=="<class>": decl=""
        if decl and "(" not in decl: # Round 12 supplied the field name without its type.
            candidates={loc for cls,loc,sig in observed if cls==c and sig==member and loc.startswith(decl) and "(" not in loc}
            if len(candidates)==1: decl=candidates.pop()
        need[c,decl,member]+=1
    missing=need-observed
    print("REST explicit references",need.total(),"missing",missing.total(),dict(missing))
    for p in rep["participants"]:
        if p["class"].rsplit("/",1)[-1] in {"SwaggerConfig","DisableSecurityConfig","BasicAuthenticationConfig","ExceptionControllerAdvice","PetClinicApplication"}:
            print("REST role",p["class"],p["kind"],p["via"])

def service(n):
    p=s/n
    rep=report(p/"new.json")
    regress(p,rep,report(p/"old.json"))
    modules=dict(l.split("\t") for l in (p/"modules.tsv").read_text().splitlines())
    kept=set(rep["kept_library_classes"])
    types={(c,t["type"]) for t in rep["seam_types"] or [] for c in t["referenced_by"]}
    members=Counter()
    for m in rep["seam_members"] or []:
        for site in m["sites"]:
            sig=m["member"]
            members[site["class"],site.get("member",""),sig]+=1
    roles={x["class"]:x["kind"] for x in rep["participants"] or []}
    need=Counter()
    classann=defaultdict(set)
    for line in (p/"attrs.tsv").read_text().splitlines():
        c,loc,k,target=line.split("\t")
        if k=="annotation" and loc=="": classann[target].add(c)
        if k=="type" and seam(target) and (c,target) not in types:
            need[c,loc,k,target]+=1
        if k in ("element","enum") and seam(target.split(".")[0]):
            if loc in ("<type>","<record>"): loc=""
            need[c,loc,k,target]+=1
    missing=Counter()
    for (c,loc,k,t),count in need.items():
        absent=count if k=="type" else max(0,count-members[c,loc,t])
        if absent: missing[c,loc,k,t]=absent
    print(n,"classes/module",dict(Counter(modules.values())),"missing kept",dict(Counter(v for c,v in modules.items() if v!="BOOT-INF/classes" and c not in kept)))
    print(n,"missing ASM",dict(Counter({k:sum(v for key,v in missing.items() if key[2]==k) for k in ("type","element","enum")})))
    (d/f"{n}-attribute-differences.tsv").write_text("class\tdeclaration\tkind\ttarget\tcount\n"+"".join("\t".join((*key,str(v)))+"\n" for key,v in sorted(missing.items())))
    (d/f"{n}-class-annotations.tsv").write_text("annotation\tapplication class\tparticipant kind\n"+"".join(f"{a}\t{c}\t{roles.get(c,'absent')}\n" for a,cls in sorted(classann.items()) for c in sorted(cls)))
    obs=set()
    for line in (p/"observations.tsv").read_text().splitlines():
        if not line.startswith("OBS\t"): continue
        _,role,c,*detail=line.split("\t")
        key=c.replace(".","/")
        generated=key not in modules and "$$" in c
        display=re.sub(r"/0x[0-9a-fA-F]+", "", c) if generated else c
        origin=modules.get(key,"runtime-generated" if generated else "unknown")
        retained="n/a" if generated else "yes" if key in kept or origin=="BOOT-INF/classes" else "no"
        obs.add((role,display," ".join(detail),origin,retained,roles.get(key,"n/a" if generated else "absent")))
    (d/f"{n}-spring.tsv").write_text("observation\tclass\tdetail\tarchive\tkept\tparticipant kind\n"+"".join("\t".join(row)+"\n" for row in sorted(obs)))
    print(n,"boot observations",len(obs),"module classes observed and absent",{r[1] for r in obs if r[4]=="no" and r[3]!="unknown"})
    print((p/"bytecode.log").read_text().split("issues")[0])
    audit=json.loads((p/"instructions.json").read_text())
    samples=[]
    for kind in ("seam","jdk"):
        for status in ("pack","open"):
            by={a[2]:a for a in audit if a[:2]==[kind,status]}
            keys=sorted(by); count=min(len(keys),40 if (kind,status)==("seam","pack") else 20)
            for i in range(count):
                a=by[keys[i*(len(keys)-1)//max(1,count-1)]]
                assert bool(a[7])==(status=="pack") or (status=="open" and any(rule[2] for rule in a[7])),a
                samples.append(a)
    rev=json.loads((p/"reverse.json").read_text())
    keys=sorted(rev)
    for i in range(min(20,len(keys))):
        sig=keys[i*(len(keys)-1)//19]
        c,loc,line,pc,op=rev[sig]
        row=next(m for m in rep["jdk_members"] if m["member"]==sig)
        assert any(site["class"]==c and site["member"]==loc and site.get("pc",0)==pc for site in row["sites"])
        samples.append(["reverse",row["status"],sig,c,loc,line,pc,"site present",op])
    (d/f"{n}-sample.tsv").write_text("list\tstatus\tmember\tclass\tmethod\tline\tpc\tmodel\topcode\n"+"".join("\t".join(map(str,a))+"\n" for a in samples))
if __name__=="__main__":
    for n in sys.argv[4:]:
        if n=="baseline": baseline()
        else: service(n)
