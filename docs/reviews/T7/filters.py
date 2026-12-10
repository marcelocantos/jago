from pathlib import Path
import json
import subprocess
import sys
import yaml
from strict import calculate
from check_sites import graph
from recompute import model_index
from routes import inventory

scratch, out = map(Path, sys.argv[1:])
folder = scratch / "kkfileview"
classes = inventory(folder)
types = model_index(Path.cwd())
cat = yaml.safe_load(Path("packs/catalog.yaml").read_text())
jdk = set(Path("packs/jdk-packages.txt").read_text().splitlines())
java = (
    Path(
        subprocess.check_output(
            ["/usr/libexec/java_home", "-v", "21"], text=True
        ).strip()
    )
    / "bin/java"
)
run = subprocess.check_output(
    [
        str(java),
        "-cp",
        str(folder / "own.jar") + ":" + str(folder / "lib/*"),
        str(out / "FilterMappings.java"),
    ],
    text=True,
)
filters = {}
for line in run.splitlines():
    if line.startswith("cn.keking.") and "\t" in line:
        cls, patterns = line.split("\t")
        filters[cls] = patterns.split()
assert len(filters) == 6
filters["cn.keking.web.filter.SecurityFilterProxy"] = ["/*"]
decl = json.loads((folder / "declarations.json").read_text())
rows = json.loads(Path("docs/census/services/kkfileview.json").read_text())[
    "operations"
]
common = set((out / "common.txt").read_text().splitlines())
with (out / "route-filters.tsv").open("w") as f:
    print(
        "operation",
        "full",
        "own",
        "route-specific",
        "still uncommon",
        "filter roots",
        sep="\t",
        file=f,
    )
    for op, o in zip(decl, rows, strict=True):
        if op["kind"] != "http":
            continue
        gr = graph(classes, op["class"].replace("/", "."), op["method"])
        actual = []
        for cls, pat in filters.items():
            if "/*" not in pat and op["path"] not in pat:
                continue
            actual.append(cls.rsplit(".", 1)[-1])
            key = (
                "doFilterInternal("
                if cls.endswith("SecurityFilterProxy")
                else "doFilter("
            )
            (sig,) = [s for s in classes[cls]["methods"] if s.startswith(key)]
            gr.update(graph(classes, cls, sig))
        strict = calculate(classes, gr, cat, types, jdk)
        print(
            o["name"],
            len(o["blockers"]),
            len(o["own_blockers"]),
            len(strict),
            len(strict - common),
            " ".join(sorted(actual)),
            file=f,
            sep="\t",
        )
