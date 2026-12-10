from collections import Counter
from pathlib import Path
import csv
import subprocess
import sys

scratch, out = map(Path, sys.argv[1:])
folder = scratch / "ruoyi"
classes = set()
for line in (folder / "mvc.txt").read_text().splitlines():
    if line.count("\t") == 3:
        classes.add(line.split("\t")[0])
java = (
    Path(
        subprocess.check_output(
            ["/usr/libexec/java_home", "-v", "21"], text=True
        ).strip()
    )
    / "bin/java"
)
result = subprocess.check_output(
    [
        str(java),
        "-cp",
        str(folder / "own.jar") + ":" + str(folder / "lib/*"),
        str(out / "RuoyiPaths.java"),
        *sorted(classes),
    ],
    text=True,
)
paths = {}
counts = Counter()
for line in result.splitlines():
    if line.count("\t") != 4:
        continue
    c, m, plain, served, verbs = line.split("\t")
    for verb in verbs.strip("[]").split(", "):
        key = (c + "." + m, (verb or "*") + " " + plain)
        paths[key] = served
        counts["unchanged" if plain == served else served.split("/")[1]] += 1
print(counts)
with (out / "ruoyi-configured-paths.tsv").open("w") as f:
    print("reported", "default application path", sep="\t", file=f)
    for row in csv.DictReader((out / "verified-paths.tsv").open(), delimiter="\t"):
        if row["service"] == "ruoyi" and row["Spring MVC"] != "n/a":
            route = row["route"]
            print(route, paths[(row["handler"], route)], sep="\t", file=f)
