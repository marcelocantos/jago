from collections import Counter
import gzip
import json
from pathlib import Path
import sys

scratch, out = map(Path, sys.argv[1:])
absent = set((out / "absent-primitive-names.txt").read_text().splitlines())
totals = Counter()
with (out / "site-summary.tsv").open("w") as f:
    print(
        "service",
        "index",
        "reported",
        "absent Java member",
        "other located at cited member",
        "other unresolved",
        "present in narrow method text",
        sep="\t",
        file=f,
    )
    for record in (out / "blocker-checks.tsv").read_text().splitlines()[1:]:
        s, i, *_ = record.split("\t")
        hits = json.load(gzip.open(scratch / s / f"checked-{i}.json.gz"))
        counts = Counter()
        for token, cls, member, site, graph, model in hits:
            label = "absent" if token in absent else "located" if site else "unresolved"
            counts[label] += 1
            counts["graph"] += graph
        totals.update(counts)
        print(
            s,
            i,
            len(hits),
            *(counts[k] for k in ("absent", "located", "unresolved", "graph")),
            sep="\t",
            file=f,
        )
print(totals)
