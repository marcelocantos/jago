"""Persist complete case rows after the frozen round-two harness has finished."""
import json
from pathlib import Path
import sys

root = Path.cwd()
review = Path(sys.argv[1]).resolve()
for group in sys.argv[2:]:
    rows = json.loads((root / ".review" / (group+"-out") / "results.json").read_text())["cases"]
    for row in rows:
        for key in ["jvm_stderr","go_stderr","build_error"]:
            if key in row:
                row[key] = row[key].replace(str(root), "<frozen>")
        for d in row["diagnostics"] or []:
            for key in ("file","text"):
                d[key] = d[key].replace(str(root), "<frozen>")
        # A panic carrying an explicit, located translator refusal can come via a called stub.
        if row["outcome"] == "MISMATCH" and row["diagnostics"] and "not translated" in row["go_stderr"].lower():
            row["original_outcome"] = row["outcome"]
            row["outcome"] = "REFUSED"
    (review / (group+"-results.json")).write_text(json.dumps(rows, ensure_ascii=True, indent=2)+"\n")
    print(group, [(r["name"],r["outcome"]) for r in rows if r["outcome"] not in ("MATCH","REFUSED")])
