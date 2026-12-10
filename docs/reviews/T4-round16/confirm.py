"""Read the preserved historical seed, original archives and live registrations beside CLI rows."""
from pathlib import Path
import csv,hashlib,json,re,sys
w,s,c,d=map(Path,sys.argv[1:])
def read(p):return json.loads(p.read_bytes())
def sha(p):return hashlib.file_digest(p.open("rb"),"sha256").hexdigest()
e=[]
def record(*x): e.append("\t".join(map(str,x)))
r15=w/"docs/reviews/T4-round15"
source=(r15/"service-evidence.py").read_text()
def report(p):return read(p)
exec(source[source.index('r=report(s/"history/historical/reports/new/r1.json")'):source.index('(d/"seeds-and-repeats.txt")')])
e.extend(evidence)
for row in (s/"ref.txt").read_text().splitlines():
    if row.startswith(("PetClinic","REST explicit references")):e.append(row)
for n in ("portal","shenyu"):
    r=read(s/n/"new.json")
    kept=set(r["kept_library_classes"])
    modules=dict(csv.reader((s/n/"modules.tsv").open(),delimiter="\t"))
    issues=[]
    for l in (s/n/"bytecode.log").read_text().splitlines():
        if l.startswith(("member\t","type\t")):issues.append(l.split("\t")[1])
        if l.startswith(("classes ","jdeps ","distinct direct members","issues ")):record(n,l)
    record(n,"oracle differences on kept/application",sum(x in kept or modules.get(x)=="BOOT-INF/classes" for x in issues))
for n in ("reitti","rest"):
    boot=s/(n+"-w")/"boot.log"
    for line in boot.read_text().splitlines():
        if "Started " in line and " in " in line:
            record(n,re.sub(r'^.*?Started ','Started ',line));break
for n in ("RepoBoot","MapperBoot","OrdinaryBoot","LifeBoot"):
    r=read(s/n/"report.json"); parts={p["class"]:p for p in r["participants"] or []}
    path=s/n/("w/boot.log" if n=="RepoBoot" else "boot.log")
    for line in path.read_text().splitlines():
        if line.startswith(("REPOSITORY ","MAPPER ","JSON ","REPO_PROXY ","SCOPED ","CALL ","PRODUCT ")):record(n,line)
    for host in {"LifeBoot":["audit/life/LifeBoot$Actual","audit/life/LifeBoot$Spare"],"RepoBoot":["audit/jpa/Rows","audit/jpa/Omitted"],"MapperBoot":["audit/mybatis/OnlyMapper"],"OrdinaryBoot":["audit/ordinary/Store","audit/ordinary/Ticket","audit/ordinary/Codec","audit/ordinary/Codec$Encoder"]}[n]:
        p=parts.get(host,{})
        record(n,host,p.get("kinds") or p.get("kind","absent"))
for cfg in ("awake","second"):
    for line in (s/"routes"/cfg/"boot.log").read_text().splitlines():
        if line.startswith(("CONSTRUCT","ROUTE\t")):record(cfg,line)
for line in (s/"mvc"/"run.log").read_text().splitlines():
    if line.startswith("MVC_RESULT"):record("MVC",line)
record("MVC",next(x for x in read(s/"mvc/report.json")["participants"] if x["class"]=="review/web/LocalController"))
parts={p["class"]:p for p in read(s/"shenyu/new.json")["participants"]}
rows=[]
for line in (s/"life-shenyu/boot.log").read_text().splitlines():
    if line.startswith("MAPPER_SCAN\t"):record("ShenYu",line)
    if not line.startswith("MAPPER_PRODUCT\t"):continue
    _,bean,cls=line.split("\t")
    path=Path(*cls.split(".")).with_suffix(".java")
    f=c/"shenyu/src/shenyu-admin/src/main/java"/path
    lines=f.read_text().splitlines()
    ann=next(i for i,l in enumerate(lines,1) if l.strip()=="@Mapper")
    declaration=next(i for i,l in enumerate(lines,1) if re.search(r'\binterface\s+'+re.escape(path.stem)+r'\b',l))
    h=parts.get(cls.replace(".","/"),{})
    rows.append([bean,cls,str(path),ann,declaration,",".join(h.get("kinds") or [h.get("kind","absent")])])
assert len(rows)==47
with (d/"shenyu-mappers.tsv").open("w") as out:
    t=csv.writer(out,delimiter="\t",lineterminator="\n");t.writerow(["registered bean","factory product interface","source","Mapper line","interface line","CLI participant"]);t.writerows(sorted(rows))
(d/"confirmations.txt").write_text("\n".join(e)+"\n")
