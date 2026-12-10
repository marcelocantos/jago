"""Independent check of corpus/pilot-replay.yaml against a reitti clone.
usage: replay_check.py <clone> <pilot-replay.yaml>
Run with python3 -I? (needs yaml; run plain)."""
import subprocess, sys, yaml
clone, path = sys.argv[1], sys.argv[2]
def git(*a): return subprocess.check_output(["git","-C",clone,*a],text=True)
d = yaml.safe_load(open(path))
kept = d["commits"]; skips = d["skips"]; pin = d["pinned"]
ksha = [c["sha"] for c in kept]; ssha = [s["sha"] for s in skips]
oldest = ksha[0]
walk = []
for line in git("log","--first-parent","--format=%H%x1f%P",pin).splitlines():
    sha, par = line.split("\x1f"); walk.append((sha, par.split()))
    if sha == oldest: break
wsha = [w[0] for w in walk]
print("walk rows:", len(walk), "kept:", len(ksha), "skips:", len(ssha))
print("kept count == 20:", len(ksha) == 20)
print("no duplicates:", len(set(ksha+ssha)) == len(ksha)+len(ssha))
print("kept/skip sets disjoint:", not set(ksha)&set(ssha))
print("union == walk set:", set(ksha)|set(ssha) == set(wsha))
print("missing from file:", [s for s in wsha if s not in set(ksha)|set(ssha)])
print("extra in file:", [s for s in ksha+ssha if s not in set(wsha)])
print("kept in walk order (oldest first):", [s for s in reversed(wsha) if s in set(ksha)] == ksha)
# skips in file order newest first?
print("skips in walk order (newest first):", [s for s in wsha if s in set(ssha)] == ssha)
par = dict(walk)
bad = []
for s in ksha:
    if len(par[s]) != 1: bad.append((s,"parents",len(par[s])))
    files = git("diff","--name-only",par[s][0],s).splitlines()
    if not any(f.startswith("src/main/java/") and f.endswith(".java") for f in files): bad.append((s,"no main java"))
print("kept problems:", bad)
for a,b in zip(ksha, ksha[1:]+[pin]):
    r = subprocess.run(["git","-C",clone,"merge-base","--is-ancestor",a,b]).returncode
    if r: print("NOT ancestor", a[:8], b[:8])
print("ancestor chain ok")
noreason = [s["sha"][:8] for s in skips if not s.get("reason")]
print("skips without reason:", noreason)
from collections import Counter
print("skip reasons:", Counter(s["reason"] if s["reason"]=="merge" else "other" for s in skips))
for s in skips:
    if s["reason"] != "merge":
        files = git("diff","--name-only",par[s["sha"]][0],s["sha"]).splitlines()
        mj = [f for f in files if f.startswith("src/main/java/") and f.endswith(".java")]
        print("nonmerge skip", s["sha"][:8], "parents", len(par[s["sha"]]), "mainjava", len(mj), "|", s["reason"][:70])
    else:
        if len(par[s["sha"]]) < 2: print("MERGE-SKIP WITH <2 PARENTS", s["sha"][:8])
for p in ("6363e638","eafbdaa7","0ca3f86f","359b4ab8","706eb56b","92691ad4","d3f0ba05","5de730c4"):
    full = git("rev-parse", p).strip()
    print(p, "kept" if full in ksha else "skipped" if full in ssha else "ABSENT", [s for s in skips+kept if s["sha"]==full][0].get("reason") or "")
