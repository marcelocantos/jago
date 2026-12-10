"""Read the fixed, local round-two recordings and tabulate full HTTP comparisons."""

import csv
import json
import sys
import tarfile
from collections import Counter
from pathlib import Path

HERE = Path(__file__).resolve().parent
FRAMING = {"Content-Length", "Transfer-Encoding"}
LINES = ("3.5", "4.0", "4.1", "4.2")
PROFILES = (
    "review-matrix", "review-login", "review-cookie", "adv-basic",
    "adv-headers", "adv-logout", "adv-method", "adv-jdbc", "pilot-review-groups",
)


def load(archive, side, line, profile):
    path = f"{side}/boot-{line}/{profile}.json"
    with archive.extractfile(path) as stream:
        return json.load(stream)["exchanges"]


def differences(left, right):
    expected, actual = left["response"], right["response"]
    diff = {}
    for field in ("status", "body"):
        if expected.get(field) != actual.get(field):
            diff[field] = [expected.get(field), actual.get(field)]
    a, b = expected["headers"], actual["headers"]
    for key in sorted((a.keys() | b.keys()) - FRAMING):
        if a.get(key) != b.get(key):
            diff[key] = [a.get(key), b.get(key)]
    if left.get("sql") != right.get("sql"):
        diff["sql"] = [left.get("sql"), right.get("sql")]
    return diff


def main():
    counts = Counter()
    writer = csv.writer(sys.stdout, delimiter="\t", lineterminator="\n")
    writer.writerow(("Boot", "profile", "case", "method", "path", "Spring status",
                     "Go status", "outcome", "class", "differences [Spring,Go]"))
    with tarfile.open(HERE / "recordings.tar.gz", "r:gz") as archive:
        for line in LINES:
            profiles = (*PROFILES, "review-model") if line == "4.0" else PROFILES
            for profile in profiles:
                recorded = load(archive, "spring", line, profile)
                replay = load(archive, "go", line, profile)
                for left, right in zip(recorded, replay, strict=True):
                    req = left["request"]
                    if right["request"] != req:
                        raise ValueError(f"request identity differs: {line} {req['id']}")
                    diff = differences(left, right)
                    spring, go = (row["response"]["status"] for row in (left, right))
                    outcome = "MISMATCH" if diff else "MATCH"
                    kind = "—"
                    if diff:
                        if spring in (401, 403) and 200 <= go < 300:
                            kind = "ADMITS-WHERE-SPRING-DENIES"
                        elif go in (401, 403) and 200 <= spring < 300:
                            kind = "DENIES-WHERE-SPRING-ADMITS"
                        else:
                            kind = "OTHER"
                    counts[outcome, kind] += 1
                    writer.writerow((line, profile, req["id"], req["method"], req["path"],
                                     spring, go, outcome, kind,
                                     json.dumps(diff, separators=(",", ":"))))
    print(dict(counts), file=sys.stderr)


if __name__ == "__main__":
    main()
