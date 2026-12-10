"""Re-run sampled, named D82 mutations in saved coverage binaries and locate their observable effects."""
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys

root=Path(sys.argv[1]).resolve()
out=Path(sys.argv[2]).resolve()
cache=root/".review/witness-bin"
rows=[]
for line in (root/"packs/models/jdk-coverage.tsv").read_text().splitlines():
    if line.startswith("#"):continue
    ref,kind,evidence=line.split("\t")
    prog,mode=evidence.rsplit(" ",1)
    owner,method=ref.split(".",1)
    package=owner.rsplit("/",1)[0]
    rows.append((package,ref,prog,mode,method))
# Four members per package in rounds until 66 slots fill. Deterministic within strata.
groups={}
for row in rows:
    groups.setdefault(row[0],[]).append(row)
for group in groups.values():
    group.sort(key=lambda r:hashlib.sha256(("round4|"+r[1]).encode()).digest())
sample=[]
for rank in range(max(map(len,groups.values()))):
    for package,g in sorted(groups.items()):
        if rank<len(g):sample.append(g[rank])
    if len(sample)>=66:break
sample=sample[:66]
if sys.argv[3]=="prepare":
    cache.mkdir(parents=True,exist_ok=True)
    (cache/"needed").write_text("\n".join(r[2] for r in sample)+"\n")
    raise SystemExit
details=[]
for package,ref,prog,mode,method in sample:
    kind,name,*rest=prog.split()
    stem=prog.replace(" ","_")
    loc=root/"internal/translate/testdata"/("gen" if kind=="gen" else "cases")/name
    member=method.split("(")[0].removeprefix("lambda:")
    word=ref.split(".")[0].split("/")[-1].split("$")[-1] if member=="<init>" else member
    calls=[]
    for src in sorted(loc.rglob("*.java")):
        for ln,line in enumerate(src.read_text().splitlines(),1):
            if re.search(r"\b"+re.escape(word)+r"\b",line):
                calls.append(f"{src.relative_to(root)}:{ln} {line.strip()}")
    argv=[cache/stem]+(cache/(stem+".args")).read_text().split()
    want=(cache/(stem+".out")).read_bytes().splitlines()
    original=subprocess.run(argv,capture_output=True,timeout=180)
    assert original.stdout.splitlines()==want
    try:
        changed=subprocess.run(argv,env=dict(os.environ,JAGO_MUTATE=ref,JAGO_MUTATE_MODE=mode),capture_output=True,timeout=25)
        lines=changed.stdout.splitlines(); status=changed.returncode; stderr=changed.stderr[:600]
    except subprocess.TimeoutExpired as err:
        lines=(err.stdout or b"").splitlines();status="deadline";stderr=b""
    first=next((i for i,(a,b) in enumerate(zip(want,lines)) if a!=b), min(len(want),len(lines)))
    render=lambda x:x.decode("utf-8","backslashreplace")[:800]
    details.append(dict(ref=ref,program=prog,mode=mode,candidate_source_lines=calls,first_changed_line=first+1,
        original_exit=original.returncode,mutant_exit=status,jvm=render(want[first]) if first<len(want) else "<end>",
        mutant=render(lines[first]) if first<len(lines) else "<end>",mutant_stderr=render(stderr),
        original_lines=len(want),mutant_lines=len(lines)))
(out/"witnesses.json").write_text(json.dumps(details,indent=2)+"\n")
# Test whether the join witness kills the same mutant on repeated schedules.
stem=cache/"case_atomics_locks"
want=(cache/"case_atomics_locks.out").read_bytes()
join=[]
join_dir=out/"join-recordings"
join_dir.mkdir(exist_ok=True)
(join_dir/"jvm.txt.gz").write_bytes(gzip.compress(want,mtime=0))
for trial in range(12):
    pr=subprocess.run([stem],env=dict(os.environ,JAGO_MUTATE="java/lang/Thread.join()V",JAGO_MUTATE_MODE="skip"),capture_output=True,timeout=60)
    (join_dir/f"go-skip-{trial+1}.txt.gz").write_bytes(gzip.compress(pr.stdout,mtime=0))
    split=pr.stdout.splitlines()
    expected=want.splitlines()
    at=next((n for n,(a,b) in enumerate(zip(expected,split)) if a!=b),min(len(expected),len(split)))
    join.append(dict(trial=trial+1,agrees=pr.returncode==0 and pr.stdout==want,exit=pr.returncode,first_difference=at+1,jvm=expected[at].decode() if at<len(expected) else "<end>",go=split[at].decode() if at<len(split) else "<end>"))
(out/"join-trials.json").write_text(json.dumps(join,indent=2)+"\n")
