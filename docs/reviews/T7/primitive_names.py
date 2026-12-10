from collections import Counter
from pathlib import Path
import os
import re
import subprocess
from recompute import read_services, counts

data = read_services(Path.cwd())
rows = [o for ops in data.values() for o in ops]
reach = Counter()
for ops in data.values():
    reach.update({b for o in ops for b in o["blockers"]})
mapping = {
    b: b.split(" ", 1)[1].removesuffix(" (method reference)")
    for b in reach
    if b.startswith("jvm-primitive ")
}
symbols = sorted({n for n in mapping.values() if re.fullmatch(r"[\w$/]+\.[\w$<>]+", n)})
jdk21 = (
    Path(
        subprocess.check_output(
            ["/usr/libexec/java_home", "-v", "21"], text=True
        ).strip()
    )
    / "bin/java"
)
missing = set(symbols)
for java in (jdk21, os.environ["REVIEW_JAVA_25_PLUS"]):
    p = subprocess.run(
        [str(java), str(Path(__file__).with_name("PrimitiveNames.java"))],
        input="\n".join(symbols),
        capture_output=True,
        text=True,
        check=True,
    )
    missing &= {
        row.split("\t")[0] for row in p.stdout.splitlines() if row.endswith("\tfalse")
    }
nonexistent = {b for b, n in mapping.items() if n in missing}
common = {b for b, n in reach.items() if n >= 5}
print(
    len(mapping),
    "primitive labels;",
    len(nonexistent),
    "name no such member on either JDK",
)
print("most frequent owners", Counter(n.split(".")[0] for n in missing).most_common(10))
print("distinct in common", len(nonexistent & common))
print("occurrences", sum(sum(b in nonexistent for b in o["blockers"]) for o in rows))
print(
    "correcting names by granting all these labels for free",
    counts(rows, common | nonexistent, "blockers"),
    counts(rows, common | nonexistent, "own_blockers"),
)
Path(__file__).with_name("absent-primitive-names.txt").write_text(
    "".join(b + "\n" for b in sorted(nonexistent))
)
