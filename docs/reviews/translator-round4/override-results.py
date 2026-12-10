"""Report whether calls actually returned, were denied by D83, or met an earlier refusal."""
import csv
import gzip
import json
from pathlib import Path
import re
import sys

out = Path(sys.argv[1])
observations = []
for release in [21, 25]:
    records = json.loads(gzip.decompress((out / "results" / f"deny{release}.json.gz").read_bytes()))
    for row in records:
        name = row["name"]
        owner, method, route = name.rsplit("_", 2)
        stdout, stderr = row["go_stdout"], row["go_stderr"]
        diags = [item["text"] for item in row["diagnostics"] or []]
        evidence = next((line for line in stderr.splitlines() if "no evidence" in line), "")
        if evidence:
            status = "D83 runtime refusal"
        elif row["go_exit"] == 0 and stdout.endswith("returned\n"):
            status = "returned"
            evidence = stdout.strip().replace("\n", " / ")
        elif row["review_outcome"] == "REFUSED":
            status = "source or reached stub refusal"
            evidence = " | ".join(diags) or stderr.splitlines()[0]
        else:
            status = row["review_outcome"]
            evidence = stderr.splitlines()[0] if stderr else stdout
        observations.append([release, owner, method, route, status, row["jvm_stdout"].strip().replace("\n"," / "), stdout.strip().replace("\n"," / "), evidence])
with (out / "override-results.tsv").open("w") as stream:
    writer = csv.writer(stream, delimiter="\t", lineterminator="\n")
    writer.writerow(["JDK", "receiver", "member", "route", "disposition", "JVM", "Go", "diagnostic or observation"])
    writer.writerows(sorted(observations))
