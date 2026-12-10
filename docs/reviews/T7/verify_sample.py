import csv
import json
import re
import sys
from pathlib import Path

scratch, out = map(Path, sys.argv[1:])
with (
    (scratch / "route-sample.tsv").open() as f,
    (out / "verified-paths.tsv").open("w") as log,
):
    reader = csv.reader(f, delimiter="\t")
    print(
        "service",
        "index",
        "route",
        "handler",
        "javap",
        "Spring MVC",
        sep="\t",
        file=log,
    )
    previous = None
    for s, i, name, roots in reader:
        if s != previous:
            declarations = json.loads((scratch / s / "declarations.json").read_text())
            spring = set()
            for line in (scratch / s / "mvc.txt").read_text().splitlines():
                m = re.fullmatch(r"([\w.$]+)\t([^\t]+)\t\[(.*?)\]\t(.*)", line)
                if m:
                    c, signature, verbs, path = m.groups()
                    for v in verbs.split(", ") if verbs else ["*"]:
                        spring.add((c, signature, v + " " + (path or "/")))
            previous = s
        op = declarations[int(i)]
        assert op["name"] == name
        owner = op["class"].replace("/", ".")
        javap = any(
            c == owner and sig == op["method"] for c, _, sig in json.loads(roots)
        )
        actual = (
            (owner, op["method"], name) in spring if op["kind"] == "http" else "n/a"
        )
        print(s, i, name, owner + "." + op["method"], javap, actual, sep="\t", file=log)
