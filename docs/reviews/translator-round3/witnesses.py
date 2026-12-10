"""Resolve the selected descriptors to operations, using the generator source for overloads."""
import gzip
from pathlib import Path
import re
import sys

review = Path(sys.argv[1])
sample = Path(".review/sample.tsv").read_text().splitlines()
rules = (review / "witness-patterns.tsv").read_text().splitlines()
assert len(sample) == len(rules) == 60
print("member\tfamily\ttrace\toperation\tresult")
for row, rule in zip(sample,rules):
    member = row.split("\t")[1]
    family, op, *result = rule.split("\t")
    found = False
    for seed in range(1,9):
        src = Path(f"internal/translate/testdata/gen/{family}/trace-{seed}.txt.gz")
        with gzip.open(src,"rt",errors="replace") as f:
            lines = f.read().splitlines()
        for i,line in enumerate(lines[:-1]):
            if not re.match(r"^#\d+ ",line) or not re.search(op,line.split(" ",1)[1]):
                continue
            value = lines[i+1]
            if result and not re.search(result[0],value):
                continue
            print(member,family,src.name,line[:245],value[:245],sep="\t")
            found = True
            break
        if found:
            break
    if not found:
        print(member,family,"","unconfirmed","",sep="\t")
