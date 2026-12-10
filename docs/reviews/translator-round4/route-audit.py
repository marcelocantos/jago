"""Classify each static route by its own source diagnostic and emitted method body."""
import csv
import json
from pathlib import Path
import re
import sys

root,out=map(Path,sys.argv[1:3])
work=root/".review"
rows=json.loads((work/"static-out/results.json").read_text())["cases"]
with (out/"route-audit.tsv").open("w") as f:
    writer=csv.writer(f,delimiter="\t",lineterminator="\n")
    writer.writerow(["package","line","member","route","result","diagnostic or body"])
    for row in rows:
        name=row["name"]
        diag=row["diagnostics"] or []
        src=(work/"final-routes"/name/"Main.java").read_text().splitlines()
        go="\n".join(p.read_text() for p in (work/"static-work/mod/cases"/name/"app").glob("*.go"))
        for i,line in enumerate(src,1):
            if " // " not in line:continue
            ref=line.split(" // ")[1]
            route=re.search(r"\b(r\d+(?:direct|lambda|ref|generic|parent\d+|sam))\(",line)
            route=route[1] if route else "protected-constructor"
            body=re.search(r"(?ms)^func [^\n]*Main_"+route+r"\([^\n]*\n(.*?)^\}",go)
            matches=[d["text"] for d in diag if d["line"]==i]
            if matches:status="diagnosed"
            elif body and "NotTranslated" in body[1]:status="stub"
            elif body:status="emitted"
            else:status="no standalone body"
            desc=" | ".join(matches) if matches else " ".join(body[1].split())[:450] if body else ""
            writer.writerow([name,i,ref,route,status,desc])
