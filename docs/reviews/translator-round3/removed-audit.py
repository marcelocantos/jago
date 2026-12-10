"""Cross-check the three generated paths per descriptor against public translator diagnostics."""
import json
from pathlib import Path
import re
import sys

review=Path(sys.argv[1]).resolve()
rows={x["name"]:x for x in json.loads((review/"removed-results.json").read_text())}
members=dict(line.split("\t") for line in (review/"removed-descriptors.tsv").read_text().splitlines())
print("case\tmember\tdirect\tmethod reference\tlambda\tprogram")
for name,member in members.items():
    row=rows[name]
    java=(review/"removed"/name/"Main.java").read_text().splitlines()
    output=Path(".review/removed-work/mod/cases")/name/"app"/f"cases_{name}__Main.go"
    go=output.read_text()
    res=[]
    for kind in ["direct","ref","lambda"]:
        m=re.search(r"func cases_"+name+r"_Main_"+kind+r"\([^\n]*\n([\s\S]*?)\n}",go)
        if not m:
            res.append("absent")
            continue
        stub="NotTranslated{" in m[1]
        hits=[d for d in row["diagnostics"] or [] if 0<d["line"]<=len(java) and Path(d["file"]).name=="Main.java" and " "+kind+"(" in java[d["line"]-1]]
        if stub and hits:
            res.append("diagnosed "+str(hits[0]["line"])+" "+hits[0]["kind"])
        elif stub:
            res.append("unlocated stub")
        else:
            res.append("emitted")
    print(name,member,*res,row["outcome"],sep="\t")
