"""A proportional, stratified sample of 20 proxy positives and 20 negatives."""

from pathlib import Path
import json
import random
import sys
from recompute import read_services
from routes import inventory


def select(rows, write):
    strata = {s: [o for o in ops if o["write"] == write] for s, ops in rows.items()}
    sizes = {s: 1 for s in rows}
    for _ in range(20 - len(rows)):
        s = max(rows, key=lambda n: len(strata[n]) / (sizes[n] + 1))
        sizes[s] += 1
    for s in sorted(rows):
        for o in random.Random(f"T7-write-{s}-{write}").sample(strata[s], sizes[s]):
            yield s, o, len(strata[s]) / sizes[s]


if __name__ == "__main__":
    scratch, work = map(Path, sys.argv[1:])
    rows = read_services(Path.cwd())
    for write in (False, True):
        for s, o, weight in select(rows, write):
            folder = scratch / s
            routes = json.loads((folder / "routes.json").read_bytes())
            c, p, sig = routes[o["name"]][0]
            args = inventory(folder)[p]["methods"][sig]
            java = p.split("$")[0].replace(".", "/") + ".java"
            sources = list((work / s / "src").rglob(java.rsplit("/", 1)[-1]))
            source = next((f for f in sources if str(f).endswith(java)), None)
            line = int(args[3][0]) if args[3] else 0
            print(
                "\n", s, write, o["name"], p, sig, round(weight, 2), str(source), line
            )
            if source and line:
                contents = source.read_text(errors="replace").splitlines()
                for text in contents[max(0, line - 2) : line + 20]:
                    print(text)
                    if text.startswith("    }"):
                        break
            print(
                "BYTECODE CALLS",
                " | ".join(
                    x[1].split(":")[0] for x in args[1] if x[0].startswith("invoke")
                ),
            )
