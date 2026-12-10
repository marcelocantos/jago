"""Name each historical program/seed with a different recorded JVM and Go transcript."""
from collections import defaultdict
from itertools import groupby
from pathlib import Path
import gzip
import json
import sys

out = Path(sys.argv[1])
groups = defaultdict(list)
with gzip.open(out / "historical.jsonl.gz", "rt") as source:
    for line in source:
        row = json.loads(line)
        groups[row["name"]].append(row)
def ranges(values):
    spans = []
    for _, items in groupby(enumerate(sorted(values)), lambda item: item[1] - item[0]):
        group = [v for i, v in items]
        spans.append(str(group[0]) if len(group) == 1 else f"{group[0]}–{group[-1]}")
    return ", ".join(spans) or "—"

lines = ["# Maker challenge seeds by JVM release", "",
         "Each generator ran at its committed operation count on seeds 101–140 and 201–260. "
         "The raw archive records the operation at the first difference, both values and the three transcript digests. "
         "The runtime targets JDK 21. These JDK 25 comparisons separately measure library-version differences.",
         "", "| Family | JDK 21 matches | JDK 21 different seeds | JDK 25 matches | JDK 25 different seeds |",
         "|---|---|---|---|---|"]
for name, rows in sorted(groups.items()):
    assert len(rows) == 100 and all(row["exit"] == 0 for row in rows)
    values = []
    for rel in (21, 25):
        differing = [r["seed"] for r in rows if f"diff{rel}" in r]
        values.extend([str(len(rows)-len(differing)), ranges(differing)])
    lines.append("| " + " | ".join([name]+values) + " |")
(out / "historical.md").write_text("\n".join(lines) + "\n")
