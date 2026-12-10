"""Join the 66 measured mutations and the individual source reviews, preserving sample order."""
import html
import json
from pathlib import Path
import sys

out = Path(sys.argv[1])
rows = json.loads((out / "witnesses.json").read_text())
opinions = (out / "witness-judgements.txt").read_text().splitlines()
assert len(rows) == len(opinions) == 66
def cell(value):
    return html.escape(str(value), quote=False).replace("|", "&#124;").replace("\n", " ").strip()

lines = [
    "# What the sampled evidence establishes",
    "",
    "The sample is stratified by declaring package, then ordered by a salted descriptor hash within each package. "
    "The evidence program, recorded mutation, first changed stdout line and exit status are measured. "
    "The last column is a judgement from reading that program. A later exit or application failure can expose "
    "a removed call without testing the returned object's contract. Full observations and candidate source locations "
    "are in [witnesses.json](witnesses.json).",
    "",
    "| Member | Program and mutation | First difference (line, JVM, mutated Go) | Mutant exit | Scope witnessed and residue |",
    "|---|---|---|---|---|",
]
for row, opinion in zip(rows, opinions, strict=True):
    values = [row["ref"], row["program"] + " / " + row["mode"],
              f'{row["first_changed_line"]} • {row["jvm"][:120]} → {row["mutant"][:120]}',
              row["mutant_exit"], opinion]
    lines.append("| " + " | ".join(map(cell, values)) + " |")
(out / "witnesses.md").write_text("\n".join(lines) + "\n")
