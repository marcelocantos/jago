"""Keep the raw exchanges and make a compact index by property and case."""
from collections import Counter
import gzip
import json
import os
from pathlib import Path
import re

R, W = [Path(os.environ[k]) for k in ("R","W")]
def stable(r):
    h={}
    for k,v in r["headers"]:
        k=k.lower()
        if k in {"date","connection","keep-alive","transfer-encoding","content-length"}:
            continue
        if k=="set-cookie":
            v=re.sub(r"=[0-9A-F]{32}","=<id>",v)
            v=re.sub(r"Expires=[^;]+","Expires=<date>",v)
        h.setdefault(k,[]).append(v)
    body=r.get("body",r.get("bodyBase64"))
    body=re.sub(r'("timestamp"\s*:\s*")\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}',r'\1<t>',body)
    body=re.sub(r'"timestamp"\s*:\s*\d{13}', '"timestamp":<millis>',body)
    return r["status"],h,body

def main():
    classes=json.loads((R/"results/classes.json").read_bytes())
    for f in sorted(W.glob("pairs-*.jsonl")):
        rows=list(map(json.loads,f.read_text().splitlines()))
        version=rows[0]["version"]
        line=".".join(version.split(".")[:2])
        base={c["name"]:stable(c["java"]) for c in rows[0]["cases"]}
        with gzip.open(R/f"results/{f.name}.gz","wb") as out:
            out.write(f.read_bytes())
        report=[]
        for r in rows:
            p=r["property"]
            diffs=[c["name"] for c in r["cases"] if "go" in c and "java" in c and stable(c["java"])!=stable(c["go"])]
            changes=[c["name"] for c in r["cases"] if "java" in c and stable(c["java"])!=base[c["name"]]]
            report.append({"property":p,"class":classes[line].get(p,"baseline"),"javaExit":r["javaExit"],"goExit":r["goExit"],
                           "changedJavaResponses":changes,"mapperChanged":r.get("mapper")!=rows[0]["mapper"] if "mapper" in r else None,
                           "compared":sum("go" in c and "java" in c for c in r["cases"]),"differentResponses":diffs,
                           "refusals":[s for s in r.get("goStartup","").splitlines() if "not implemented" in s]})
        print(line,len(rows),"startup",[(r["property"],r["javaExit"],r["goExit"]) for r in report if r["goExit"] or r["javaExit"]])
        for r in report:
            if r["differentResponses"]:print(r["property"],r["differentResponses"])
        (R/f"results/properties-{version}.json").write_text(json.dumps(report,indent=1)+"\n")
if __name__=="__main__":
    main()
