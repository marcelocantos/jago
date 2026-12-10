"""Check the frozen first-parent ledger against an independent reitti clone."""
from pathlib import Path
import subprocess
import sys

import yaml

def git(*args):
    return subprocess.check_output(["git","-C",sys.argv[1],*args],text=True)

data = yaml.safe_load(Path("corpus/pilot-replay.yaml").read_text())
kept = data["commits"]
old = kept[0]["sha"]
pin = data["pinned"]
log = git("log","--first-parent","--date=short","--format=%H%x1f%P%x1f%ad%x1f%s",pin)
rows = []
for line in log.splitlines():
    sha, parents, date, subject = line.split("\x1f")
    rows.append((sha, parents.split(), date, subject))
    if sha == old:
        break
assert rows[-1][0] == old
commits = {r["sha"]: r for r in kept}
skips = {r["sha"]: r for r in data["skips"]}
assert len(kept) == len(commits) == 20
assert len(skips) == len(data["skips"])
assert set(commits).isdisjoint(skips)
assert {r[0] for r in rows} == set(commits) | set(skips)
assert [s for s,*_ in reversed(rows) if s in commits] == list(commits)
for a,b in zip(kept, kept[1:]+[{"sha":pin}]):
    git("merge-base","--is-ancestor",a["sha"],b["sha"])
print("All 19 kept pairs and newest-to-pin are ancestors.")
for sha,parents,date,subject in rows:
    row = (commits|skips)[sha]
    if str(row["date"])!=date or row["subject"]!=subject:
        print("metadata differs",sha,date,subject)
    paths = git("diff","--name-only",parents[0],sha).splitlines()
    java = [p for p in paths if p.startswith("src/main/java/") and p.endswith(".java")]
    if sha in commits:
        assert java and len(parents)==1
    elif row["reason"]=="merge":
        assert len(parents)>1
    else:
        assert row["reason"] and (not java or row["reason"].startswith("refactor"))
        print("skip",sha[:10],row["reason"],", ".join(paths[:3]))
print(len(rows),"first-parent rows,",len(skips),"named skips,",len(commits),"kept")
