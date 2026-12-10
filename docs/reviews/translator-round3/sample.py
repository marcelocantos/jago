"""Run from frozen tree. Report reproducible strata and candidate source/trace witnesses."""
import gzip
import hashlib
from pathlib import Path
import re

models = Path("packs/models")
gen = Path("internal/translate/testdata/gen")
owners = {}
for model in models.glob("jdk-*.yaml"):
    for typ in re.findall(r"^  (java/[\w/$]+):$", model.read_text(), re.M):
        owners[typ] = model.stem
strata = {}
for line in (models / "jdk-coverage.tsv").read_text().splitlines():
    if line.startswith("#"):
        continue
    member, why, families = line.split("\t")
    if why != "gen" or "(" not in member or "()" in member or ".<init>" in member:
        continue
    strata.setdefault(owners[member.split(".")[0]], []).append((member, families))
for model, rows in sorted(strata.items()):
    rows.sort(key=lambda row: hashlib.sha256(row[0].encode()).digest())
    for member, families in rows[:15 if model == "jdk-util" else 10]:
        meth = member.split(".")[1].split("(")[0]
        hits = []
        for family in families.split(","):
            source = (gen / family / "Main.java").read_text().splitlines()
            loc = [str(i) for i, l in enumerate(source,1) if "." + meth + "(" in l]
            with gzip.open(gen / family / "trace-1.txt.gz", "rt", errors="replace") as f:
                candidates = [line.strip() for line in f if line.startswith("#") and re.search(r"(?<![a-zA-Z])"+re.escape(meth)+r"(?![a-zA-Z])",line)]
            hits.append(f"{family}@{','.join(loc[:10])} " + " | ".join(candidates[:3]))
        print(model,member," / ".join(hits),sep="\t")
