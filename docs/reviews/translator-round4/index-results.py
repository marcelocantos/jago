"""Produce the outcome index from recorded process rows, including cases that cannot run in Go."""
from collections import Counter
import gzip
import json
from pathlib import Path
import sys

base=Path(sys.argv[1])
dest=base/"results"
lines=["# Outcomes by program","","Counts are ordered match / refused / different / broken. Build failures, crashes and hangs are distinguished below. The JSON retains the original harness classification and both process streams. A source-refused main has no Go run.","","| Set | Counts |","|---|---|"]
items=[]
for path in sorted(dest.glob("*.json.gz")):
    rows=json.loads(gzip.decompress(path.read_bytes()))
    if not isinstance(rows,list) or not rows or "review_outcome" not in rows[0]:continue
    name=path.name.removesuffix(".json.gz")
    count=Counter(r["review_outcome"] for r in rows)
    metrics=[count["MATCH"],count["REFUSED"],count["MISMATCH"],sum(count[k] for k in ["BUILD_FAILURE","CRASH","HANG"])]
    lines.append(f"| [{name}]({path.name}) | "+"/".join(map(str,metrics))+" |")
    items.extend(["","## "+name,""])
    for kind in ["MATCH","REFUSED","MISMATCH","BUILD_FAILURE","CRASH","HANG"]:
        ids=[r["name"] for r in rows if r["review_outcome"]==kind]
        if ids:items.append("- **"+kind+"** — "+", ".join("`"+n+"`" for n in ids)+".")
(dest/"index.md").write_text("\n".join(lines+items)+"\n")
